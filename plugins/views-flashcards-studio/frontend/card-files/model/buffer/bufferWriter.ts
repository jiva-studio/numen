import { getNow } from '@numen/ui'
import type { NoteErrorCode, Notes, OpenNotesOptions } from '../../../lib/buffer/types'
import { convertErrorCode } from '../../../lib/buffer/state'
import { markUnreachable, type BufferTab } from './bufferTab'

/** The write errors that the next edit retries, as in the notes editor. */
export const RETRYABLE_ERRORS: readonly NoteErrorCode[] = [
  'tooLarge',
  'bodyUnwritable',
  'unreachable',
]

function finishWrite(tab: BufferTab, body: string, path: string | undefined): void {
  // An edit made while the write was in flight stays unsaved, with its own flush scheduled.
  if (tab.state === 'saving') tab.state = 'clean'
  tab.error = null
  tab.keepOverride = false
  tab.filePath = path ?? tab.filePath
  tab.baseline = { prose: body, stat: path ?? '' }
}

function failWrite(tab: BufferTab, code: string): void {
  if (code === 'changed') {
    tab.state = 'stale'
    return
  }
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

  async function write(id: string): Promise<void> {
    const tab = tabs.get(id)
    if (!tab || tab.state !== 'unsaved') return
    clear(id)
    tab.state = 'saving'
    const observed = tab.keepOverride ? null : tab.baseline
    const body = tab.body
    try {
      const res = await notes.write(tab.path, body, observed)
      if (!tabs.has(id)) return
      if (res.ok) finishWrite(tab, body, res.value.at)
      else failWrite(tab, res.error)
    } catch {
      if (tabs.has(id)) markUnreachable(tab)
    }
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
