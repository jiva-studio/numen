import { ref, toValue, type MaybeRef } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { NoteApi, NoteBaseline, NoteRead } from '../lib/note'

const NOT_READ_ERROR = 'The note has not been read yet.'

/**
 * The note at `path`, which a rename changes: the prose being edited, and the version of it the core last gave. One
 * write runs at a time, and the next one starts from what it wrote.
 */
export function createOpenNote(
  notes: Pick<NoteApi, 'readNote' | 'writeNote'>,
  path: MaybeRef<string>,
) {
  const prose = ref('')
  const isReading = ref(true)
  let hasRead = false
  let readProse = ''
  let lastRead = 0
  let isRefreshPending = false
  let baseline: NoteBaseline | null = null
  let lastWrite: Promise<unknown> = Promise.resolve()

  const applyRead = (answer: NoteRead): void => {
    prose.value = answer.prose
    readProse = answer.prose
    baseline = answer.stamp ? { prose: answer.prose, stamp: answer.stamp } : null
    hasRead = true
  }

  const hasEdits = (): boolean => prose.value !== readProse

  /** Reads the note into `prose`, then again when it changed while it was being read. */
  async function read(): Promise<Result<null>> {
    isReading.value = true
    lastRead += 1
    try {
      const answer = await notes.readNote(toValue(path))
      if (!answer.ok) return answer
      applyRead(answer.value)
    } finally {
      isReading.value = false
    }
    if (isRefreshPending) await refresh()
    return { ok: true, value: null }
  }

  /**
   * Reads the note again after it changed underneath, once the read under way is done. Edits not yet written are
   * kept, and so is the text shown when the note cannot be read.
   */
  async function refresh(): Promise<void> {
    isRefreshPending = isReading.value
    if (isRefreshPending || !hasRead || hasEdits()) return
    const asked = ++lastRead
    const answer = await notes.readNote(toValue(path))
    if (answer.ok && asked === lastRead && !hasEdits()) applyRead(answer.value)
  }

  async function write(): Promise<Result<null>> {
    if (isReading.value || !hasRead) return asFailure(NOT_READ_ERROR)
    const text = prose.value
    const answer = await notes.writeNote(toValue(path), text, baseline)
    if (!answer.ok) return answer
    // A read started before the write gives the text from before it.
    lastRead += 1
    readProse = text
    const stamp = answer.value ?? baseline?.stamp
    baseline = stamp ? { prose: text, stamp } : null
    return asValue(null)
  }

  function runAfterLastWrite(run: () => Promise<Result<null>>): Promise<Result<null>> {
    const next = lastWrite.then(run, run)
    lastWrite = next
    return next
  }

  /** Writes `prose` against the version `read` gave; refuses until a read has succeeded. */
  const keep = (): Promise<Result<null>> => runAfterLastWrite(write)

  async function writeEdits(): Promise<Result<null>> {
    if (!hasEdits()) return asValue(null)
    const answer = await write()
    // The core ends the text with a line break, and the field shows the text it holds.
    if (answer.ok) runInBackground(refresh(), reportFailure)
    return answer
  }

  /** Writes `prose` when it has edits the core does not hold yet, and reads the note again. */
  const keepEdits = (): Promise<Result<null>> => runAfterLastWrite(writeEdits)

  return { prose, isReading, read, refresh, keep, keepEdits }
}
