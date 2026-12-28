import { getNow } from '@numen/ui'
import type { NoteErrorCode, Notes, OpenNotesOptions } from '../../../lib/buffer/types'
import { convertErrorCode } from '../../../lib/buffer/state'
import { isDirty, markGone, markUnreachable, type BufferTab } from './bufferTab'

/** The write errors that the next edit retries, as in the notes editor. */
export const RETRYABLE_ERRORS: readonly NoteErrorCode[] = [
  'tooLarge',
  'bodyUnwritable',
  'unreachable',
  'changed',
]

/** Makes a tab stopped by a retryable error ready for the next write. */
export function resumeFailedWrite(tab: BufferTab): void {
  if (tab.state !== 'error' || !isDirty(tab)) return
  if (tab.error === null || !RETRYABLE_ERRORS.includes(tab.error)) return
  tab.state = 'unsaved'
  tab.error = null
}

function finishWrite(tab: BufferTab, body: string, path: string | undefined): void {
  // An edit made while the write was in flight stays unsaved, with its own flush scheduled.
  if (tab.state === 'saving') tab.state = 'clean'
  tab.error = null
  tab.shouldCreateFile = false
  tab.unansweredText = null
  tab.filePath = path ?? tab.filePath
  tab.baseline = { prose: body, stat: path ?? '' }
}

function failWrite(tab: BufferTab, code: string): void {
  if (code === 'notFound') return markGone(tab)
  tab.state = 'error'
  tab.error = convertErrorCode(code)
}

/** Writes the tabs: a tab is written once its edits pause, or once they have waited the longest allowed. */
export function createBufferWriter(
  notes: Notes,
  tabs: ReadonlyMap<string, BufferTab>,
  limits: OpenNotesOptions['limits'],
) {
  const timers = new Map<string, ReturnType<typeof setTimeout>>()
  const firstChangeTime = new Map<string, number>()
  const sending = new Map<string, Promise<void>>()
  const debounceMs = limits?.debounceMs ?? 1000
  const maxWaitMs = limits?.maxWaitMs ?? 5000

  function clear(id: string): void {
    const timer = timers.get(id)
    if (timer) {
      clearTimeout(timer)
      timers.delete(id)
    }
    firstChangeTime.delete(id)
  }

  /** Takes the file as the baseline when it has the text of the write that got no answer. */
  async function checkUnansweredText(tab: BufferTab, path: string, text: string): Promise<void> {
    const res = await notes.read(path)
    if (res.ok && notes.isSameText(res.value.body, text)) {
      tab.baseline = { prose: text, stat: res.value.at ?? '' }
      tab.shouldCreateFile = false
    }
    tab.unansweredText = null
  }

  async function send(tab: BufferTab): Promise<void> {
    clear(tab.id)
    tab.state = 'saving'
    tab.generation += 1
    const { path } = tab
    try {
      if (tab.unansweredText !== null) await checkUnansweredText(tab, path, tab.unansweredText)
    } catch {
      return markUnreachable(tab)
    }
    const { body } = tab
    try {
      const res = await notes.write(path, body, tab.shouldCreateFile ? null : tab.baseline)
      if (res.ok) return finishWrite(tab, body, res.value.at)
      // A file renamed during its write is missing only at its old path.
      if (res.error === 'notFound' && tab.path !== path) return send(tab)
      failWrite(tab, res.error)
    } catch {
      tab.unansweredText = body
      markUnreachable(tab)
    }
  }

  /** Writes the unsaved text of a tab. The writes of one tab run one after another, each over the file of the one before. */
  function write(id: string): Promise<void> {
    const running = sending.get(id)
    if (running) return running.then(() => write(id))
    const tab = tabs.get(id)
    if (!tab || tab.state !== 'unsaved') return Promise.resolve()
    const sent = send(tab).finally(() => sending.delete(id))
    sending.set(id, sent)
    return sent
  }

  function schedule(id: string): void {
    const existing = timers.get(id)
    if (existing) {
      clearTimeout(existing)
    }
    const now = getNow()
    if (!firstChangeTime.has(id)) {
      firstChangeTime.set(id, now)
    }
    const first = firstChangeTime.get(id)!
    const remaining = Math.max(0, maxWaitMs - (now - first))
    const wait = Math.min(debounceMs, remaining)

    const timer = setTimeout(() => {
      clear(id)
      write(id).catch(() => markUnreachable(tabs.get(id)))
    }, wait)
    timers.set(id, timer)
  }

  return { write, schedule, clear }
}
