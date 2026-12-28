/**
 * Pure state machine transitions and effects of one open file: its editing and its auto-save.
 */
import { getRenamedPath, type FileText } from '@numen/plugin-host'
import { getWriteDelay } from '@numen/ui'
import type { PathRename } from '@/shared/lib/paths'
import {
  isDirty,
  getState,
  RETRYABLE_ERRORS,
  type Effect,
  type Event,
  type ReadResult,
  type Tab,
  type Transition,
  type WriteResult,
} from './tabState'

export * from './tabState'

/** An event that requests an action and carries no payload. */
type RequestedKind = Exclude<Event['kind'], 'read' | 'edited' | 'checked' | 'written' | 'changed'>

export const applyTabEvent = (tab: Tab, event: Event): Transition => {
  switch (event.kind) {
    case 'read':
      return applyRead(tab, event)
    case 'edited':
      return applyEdit(tab, event.at)
    case 'checked':
      return applyCheck(tab, event.written)
    case 'written':
      return applyWrite(tab, event.answer)
    case 'changed':
      return applyChange(tab, event)
    default:
      return applyRequestedKind(tab, event.kind)
  }
}

const applyRequestedKind = (tab: Tab, kind: RequestedKind): Transition => {
  switch (kind) {
    // Stryker disable next-line ConditionalExpression,BlockStatement: Falling through to save performs the same transition.
    case 'timerFired':
      return applyTimer(tab)
    case 'save':
      return applySave(tab)
    case 'flush':
      return applyFlush(tab)
    case 'keepLocal':
      return applyKeep(tab)
    case 'takeFile':
      return applyTake(tab)
    case 'close':
      return applyClose(tab)
    case 'resumeClose':
      return applyResumedClose(tab)
  }
}

const keepTab = (tab: Tab): Transition => ({ tab, effects: [] })

const resumeWrites = (tab: Tab): Transition => ({
  tab,
  effects: [{ kind: 'startTimer', after: getWriteDelay(0, 0) }],
})

const applyBody = (tab: Tab, body: string, revision: string | null): Transition => ({
  tab: { ...tab, savedText: body, revision, editorText: body, since: null },
  effects: body === tab.editorText ? [] : [{ kind: 'replace', body }],
})

const getBaseline = (tab: Tab): FileText | null =>
  // Stryker disable next-line ConditionalExpression: Unsaved transitions require non-null written.
  tab.savedText === null || tab.revision === null
    ? null
    : { text: tab.savedText, at: tab.revision }

const beginRead = (tab: Tab): Transition => {
  const reading = tab.reading + 1
  return {
    tab: { ...tab, reading, hasPendingRead: false },
    effects: [{ kind: 'read', path: tab.path, generation: reading }],
  }
}

const beginWrite = (tab: Tab, baseline: FileText | null): Transition => ({
  tab: {
    ...tab,
    pendingWrite: tab.editorText,
    hasPendingWrite: false,
    hasPendingRead: false,
    reading: tab.reading + 1,
  },
  effects: [
    {
      kind: 'write',
      path: tab.path,
      body: tab.editorText,
      baseline,
      unansweredText: tab.unansweredText,
    },
  ],
})

const applyRead = (
  tab: Tab,
  read: { readonly generation: number; readonly answer: ReadResult },
): Transition => {
  // A write takes the next generation too: a read that started before it holds an older text.
  if (read.generation !== tab.reading) return keepTab(tab)
  const { answer } = read
  const loading = getState(tab) === 'loading'
  if (answer.kind === 'error') {
    return loading ? keepTab({ ...tab, error: answer.error }) : keepTab(tab)
  }
  if (answer.kind === 'missing') {
    return loading ? applyBody(tab, '', null) : keepTab({ ...tab, isDeleted: true })
  }
  return applyReadBody(tab, answer)
}

const applyReadBody = (tab: Tab, answer: { body: string; at: string }): Transition => {
  const { body, at: revision } = answer
  const state = getState(tab)
  if (state === 'loading') return applyBody(tab, body, revision)
  if (state === 'gone' && isDirty(tab)) return resumeWrites({ ...tab, isDeleted: false })
  if (state === 'gone') return applyBody({ ...tab, isDeleted: false }, body, revision)
  if (isDirty(tab)) return keepTab(tab)
  return applyBody(tab, body, revision)
}

const isRetryable = (tab: Tab): boolean =>
  // Stryker disable next-line ConditionalExpression: RETRYABLE_ERRORS.includes(null) evaluates to false.
  tab.savedText !== null && tab.error !== null && RETRYABLE_ERRORS.includes(tab.error)

const applyEdit = (tab: Tab, editTime: number): Transition => {
  if (getState(tab) === 'loading') return keepTab({ ...tab, isEdited: true })
  const error = isRetryable(tab) ? null : tab.error
  const since = tab.since ?? editTime
  const next: Tab = { ...tab, isEdited: true, since, error }
  return {
    tab: next,
    effects: [{ kind: 'startTimer', after: getWriteDelay(since, editTime) }],
  }
}

const applyTimer = (tab: Tab): Transition => {
  const state = getState(tab)
  // Stryker disable next-line ConditionalExpression,EqualityOperator,StringLiteral: Loading state returns keepTab either way.
  if (state === 'loading') return keepTab(tab)
  if (state === 'unsaved') return beginWrite(tab, getBaseline(tab))
  if (state === 'saving') return { tab: { ...tab, hasPendingWrite: true }, effects: [] }
  return keepTab(tab)
}

const applyCheck = (tab: Tab, written: FileText | null): Transition =>
  keepTab({
    ...tab,
    unansweredText: null,
    ...(written ? { savedText: written.text, revision: written.at } : {}),
  })

const applyMissingFile = (tab: Tab, path: string): Transition => {
  const unwritten: Tab = { ...tab, pendingWrite: null, hasPendingWrite: false }
  // A file renamed while its write was in flight is missing only at its old path.
  if (path !== tab.path) return beginWrite(unwritten, getBaseline(unwritten))
  return keepTab({ ...unwritten, isDeleted: true, since: null })
}

const applyWrite = (tab: Tab, answer: WriteResult): Transition => {
  if (tab.pendingWrite === null) return keepTab(tab)
  if (answer.kind === 'missing') return applyMissingFile(tab, answer.path)
  if (answer.kind === 'unanswered') {
    return keepTab({
      ...tab,
      pendingWrite: null,
      hasPendingWrite: false,
      unansweredText: tab.pendingWrite,
      error: 'unreachable',
    })
  }
  if (answer.kind === 'error') {
    return {
      tab: { ...tab, pendingWrite: null, hasPendingWrite: false, error: answer.error },
      effects: [],
    }
  }
  const content: Tab = {
    ...tab,
    savedText: tab.pendingWrite,
    revision: answer.at,
    pendingWrite: null,
    unansweredText: null,
    since: null,
    isDeleted: false,
  }
  if (tab.hasPendingWrite) return beginWrite(content, getBaseline(content))
  return tab.hasPendingRead && getState(content) === 'clean' ? beginRead(content) : keepTab(content)
}

const applyChange = (
  tab: Tab,
  change: { readonly paths: readonly string[]; readonly renamed: readonly PathRename[] },
): Transition => {
  const { paths, renamed } = change
  const renamedPath = getRenamedPath(renamed, tab.path)
  const next = renamedPath ? { ...tab, path: renamedPath, isDeleted: false } : tab

  const mine = paths.length === 0 || paths.includes(next.path) || renamedPath !== ''
  const state = getState(next)
  if (tab.isDeleted && state === 'unsaved') return resumeWrites(next)
  if (!mine) return keepTab(next)
  if (state === 'saving') return keepTab({ ...next, hasPendingRead: true })
  return state === 'clean' || state === 'gone' ? beginRead(next) : keepTab(next)
}

const applySave = (tab: Tab): Transition => {
  const state = getState(tab)
  if (state === 'unsaved') return beginWrite(tab, getBaseline(tab))
  if (state === 'saving') return { tab: { ...tab, hasPendingWrite: true }, effects: [] }
  return keepTab(tab)
}

/**
 * A tab whose dirty text is not in the vault: an error stopped its write, or its file was deleted and
 * writing it would make the file again, which only the person decides.
 */
export const isUnsavedTab = (tab: Tab): boolean =>
  tab.savedText !== null &&
  isDirty(tab) &&
  (getState(tab) === 'stuck' || getState(tab) === 'gone')

const applyFlush = (tab: Tab): Transition => {
  const state = getState(tab)
  // A deleted file is not written back by a flush: only the person decides to make it again.
  if (isUnsavedTab(tab) && isRetryable(tab)) {
    const going = beginWrite({ ...tab, error: null }, getBaseline(tab))
    return { tab: going.tab, effects: [{ kind: 'cancelTimer' }, ...going.effects] }
  }
  if (state === 'unsaved') {
    const going = beginWrite(tab, getBaseline(tab))
    return { tab: going.tab, effects: [{ kind: 'cancelTimer' }, ...going.effects] }
  }
  if (state === 'saving') {
    return {
      tab: { ...tab, hasPendingWrite: tab.editorText !== tab.pendingWrite },
      effects: [{ kind: 'cancelTimer' }],
    }
  }
  return { tab, effects: [{ kind: 'cancelTimer' }] }
}

const applyKeep = (tab: Tab): Transition => {
  if (getState(tab) === 'gone') return beginWrite(tab, null)
  if (!isUnsavedTab(tab)) return keepTab(tab)
  return beginWrite({ ...tab, error: null }, tab.isDeleted ? null : getBaseline(tab))
}

const applyTake = (tab: Tab): Transition => {
  if (!isUnsavedTab(tab) || tab.savedText === null) return keepTab(tab)
  const reading = tab.reading + 1
  return {
    tab: {
      ...tab,
      editorText: tab.savedText,
      pendingWrite: null,
      hasPendingWrite: false,
      unansweredText: null,
      error: null,
      since: null,
      reading,
    },
    effects: [
      { kind: 'cancelTimer' },
      { kind: 'replace', body: tab.savedText },
      { kind: 'read', path: tab.path, generation: reading },
    ],
  }
}

const KEEP_OPEN: Effect = { kind: 'keepOpen' }

const beginClosingWrite = (tab: Tab): Transition => {
  const { tab: writing, effects } = beginWrite(tab, getBaseline(tab))
  return { tab: writing, effects: [...effects, KEEP_OPEN] }
}

const applyResumedClose = (tab: Tab): Transition =>
  isUnsavedTab(tab) ? { tab, effects: [KEEP_OPEN] } : applyClose(tab)

const applyClose = (tab: Tab): Transition => {
  const state = getState(tab)
  if (isUnsavedTab(tab)) {
    // A deleted file is not written back by a close: only the person decides to make it again.
    if (state === 'gone') return { tab, effects: [KEEP_OPEN] }
    return beginClosingWrite({ ...tab, error: null })
  }
  if (state === 'unsaved') return beginClosingWrite(tab)
  if (state === 'saving') {
    return {
      tab: { ...tab, hasPendingWrite: tab.editorText !== tab.pendingWrite },
      effects: [KEEP_OPEN],
    }
  }
  return { tab, effects: [{ kind: 'close' }] }
}
