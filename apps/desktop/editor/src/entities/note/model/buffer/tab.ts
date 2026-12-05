/**
 * Pure state machine transitions and effects for note tab editing and auto-save.
 */
import {
  isDirty,
  getState,
  DEFAULT_WRITE_LIMITS,
  RETRYABLE_ERRORS,
  type Event,
  type Move,
  type NoteBaseline,
  type ReadResult,
  type Tab,
  type Transition,
  type WriteLimits,
  type WriteResult,
} from './tabState'

export * from './tabState'

/** An event that requests an action and carries no payload. */
type RequestedKind = Exclude<Event['kind'], 'read' | 'edited' | 'written' | 'changed'>

export const transitionTab = (
  tab: Tab,
  event: Event,
  limits: WriteLimits = DEFAULT_WRITE_LIMITS,
): Transition => {
  switch (event.kind) {
    case 'read':
      return applyRead(tab, event.generation, event.answer)
    case 'edited':
      return applyEdit(tab, event, limits)
    case 'written':
      return applyWrite(tab, event.answer)
    case 'changed':
      return applyChange(tab, event.paths, event.renamed)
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
  }
}

const keepTab = (tab: Tab): Transition => ({ tab, effects: [] })

const applyBody = (tab: Tab, body: string, revision: string | null): Transition => ({
  tab: { ...tab, savedText: body, revision, editorText: body, since: null },
  effects: body === tab.editorText ? [] : [{ kind: 'replace', body }],
})

const getBaseline = (tab: Tab): NoteBaseline | null =>
  // Stryker disable next-line ConditionalExpression: Unsaved transitions require non-null written.
  tab.savedText === null || tab.revision === null
    ? null
    : { prose: tab.savedText, stat: tab.revision }

const beginWrite = (tab: Tab, baseline: NoteBaseline | null): Transition => ({
  tab: { ...tab, pendingWrite: tab.editorText, hasPendingWrite: false, isStale: false },
  effects: [{ kind: 'write', path: tab.path, body: tab.editorText, baseline }],
})

const applyRead = (tab: Tab, generation: number, answer: ReadResult): Transition => {
  const loading = getState(tab) === 'loading'
  const isStale = generation !== tab.reading
  if (answer.kind === 'error') {
    return loading && !isStale
      ? { tab: { ...tab, error: answer.error }, effects: [] }
      : keepTab(tab)
  }
  if (answer.kind === 'missing') {
    if (isStale) return keepTab(tab)
    return loading ? applyBody(tab, '', null) : keepTab({ ...tab, isDeleted: true })
  }
  return applyReadBody(tab, answer, isStale)
}

const applyReadBody = (
  tab: Tab,
  answer: { body: string; at: string },
  isStale: boolean,
): Transition => {
  const { body, at: revision } = answer
  if (isStale) return keepTab(tab)
  const state = getState(tab)
  if (state === 'loading') return applyBody(tab, body, revision)
  if (state === 'gone' && isDirty(tab)) return keepTab({ ...tab, isDeleted: false, isStale: true })
  if (state === 'gone') return applyBody({ ...tab, isDeleted: false }, body, revision)
  if (state === 'stale') return applyBody({ ...tab, isStale: false }, body, revision)
  if (isDirty(tab)) return keepTab(tab)
  return applyBody(tab, body, revision)
}

const getWriteDelay = (since: number, now: number, limits: WriteLimits): number =>
  Math.max(0, Math.min(limits.quiet, since + limits.bound - now))

const isRetryable = (tab: Tab): boolean =>
  // Stryker disable next-line ConditionalExpression: RETRYABLE_ERRORS.includes(null) evaluates to false.
  tab.savedText !== null && tab.error !== null && RETRYABLE_ERRORS.includes(tab.error)

const applyEdit = (
  tab: Tab,
  edit: { body: string; at: number },
  limits: WriteLimits,
): Transition => {
  const { body, at: editTime } = edit
  const state = getState(tab)
  if (state === 'loading') return keepTab({ ...tab, editorText: body })
  const error = isRetryable(tab) ? null : tab.error
  const since = tab.since ?? editTime
  const next: Tab = { ...tab, editorText: body, since, error }
  if (state === 'stale') return keepTab(next)
  return {
    tab: next,
    effects: [{ kind: 'startTimer', after: getWriteDelay(since, editTime, limits) }],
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

const applyWrite = (tab: Tab, answer: WriteResult): Transition => {
  if (tab.pendingWrite === null) return keepTab(tab)
  if (answer.kind === 'error') {
    return {
      tab: { ...tab, pendingWrite: null, hasPendingWrite: false, error: answer.error },
      effects: [],
    }
  }
  if (answer.kind === 'changed') {
    return {
      tab: { ...tab, pendingWrite: null, hasPendingWrite: false, isStale: true, since: null },
      effects: [],
    }
  }
  const content: Tab = {
    ...tab,
    savedText: tab.pendingWrite,
    revision: answer.at,
    pendingWrite: null,
    since: null,
    isDeleted: false,
  }
  return tab.hasPendingWrite ? beginWrite(content, getBaseline(content)) : keepTab(content)
}

const applyChange = (tab: Tab, paths: readonly string[], renames: readonly Move[]): Transition => {
  const went = renames.find((one) => one.from === tab.path)
  const next = went ? { ...tab, path: went.to, isDeleted: false } : tab

  const mine = paths.length === 0 || paths.includes(next.path) || went !== undefined
  const state = getState(next)
  if (!mine || (state !== 'clean' && state !== 'gone')) return keepTab(next)
  const nextReading = next.reading + 1
  return {
    tab: { ...next, reading: nextReading },
    effects: [{ kind: 'read', path: next.path, generation: nextReading }],
  }
}

const applySave = (tab: Tab): Transition => {
  const state = getState(tab)
  if (state === 'unsaved') return beginWrite(tab, getBaseline(tab))
  if (state === 'saving') return { tab: { ...tab, hasPendingWrite: true }, effects: [] }
  return keepTab(tab)
}

/**
 * A tab whose dirty text is not in the vault: an error stopped it for a reason another attempt may
 * clear, or its file was deleted and writing it would make the file again, which only the person decides.
 */
export const isUnsavedTab = (tab: Tab): boolean =>
  isDirty(tab) && ((getState(tab) === 'stuck' && isRetryable(tab)) || getState(tab) === 'gone')

const applyFlush = (tab: Tab): Transition => {
  const state = getState(tab)
  // A deleted file is not written back by a flush: only the person decides to make it again.
  if (state === 'stuck' && isUnsavedTab(tab)) {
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
  const state = getState(tab)
  if (state !== 'stale' && state !== 'gone') return keepTab(tab)
  return beginWrite(tab, null)
}

const applyTake = (tab: Tab): Transition => {
  const state = getState(tab)
  if (isUnsavedTab(tab) && tab.savedText !== null) {
    return {
      tab: { ...tab, editorText: tab.savedText, error: null, since: null },
      effects: [{ kind: 'cancelTimer' }, { kind: 'replace', body: tab.savedText }],
    }
  }
  if (state !== 'stale') return keepTab(tab)
  const nextReading = tab.reading + 1
  return {
    tab: { ...tab, reading: nextReading },
    effects: [{ kind: 'read', path: tab.path, generation: nextReading }],
  }
}

export const isHoldingText = (tab: Tab): boolean =>
  getState(tab) === 'stale' || (getState(tab) === 'gone' && isDirty(tab))

const applyClose = (tab: Tab): Transition => {
  const state = getState(tab)
  // Stryker disable next-line LogicalOperator,ConditionalExpression: Stuck state implies truthy tab.error and vice versa.
  if (tab.error && state === 'stuck') {
    if (tab.savedText !== null && isDirty(tab) && RETRYABLE_ERRORS.includes(tab.error)) {
      return { tab, effects: [{ kind: 'reportError', error: tab.error }, { kind: 'keepOpen' }] }
    }
    return { tab, effects: [{ kind: 'reportError', error: tab.error }, { kind: 'close' }] }
  }
  // Stryker disable next-line ConditionalExpression,EqualityOperator,StringLiteral: Loading state returns close effect either way.
  if (state === 'loading') return { tab, effects: [{ kind: 'close' }] }
  if (isHoldingText(tab)) return { tab, effects: [{ kind: 'keepOpen' }] }
  if (state === 'unsaved') {
    const going = beginWrite(tab, getBaseline(tab))
    return { tab: going.tab, effects: [...going.effects, { kind: 'keepOpen' }] }
  }
  if (state === 'saving') {
    return {
      tab: { ...tab, hasPendingWrite: tab.editorText !== tab.pendingWrite },
      effects: [{ kind: 'keepOpen' }],
    }
  }
  return { tab, effects: [{ kind: 'close' }] }
}
