import { ref, toValue, type MaybeRef } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { NoteApi } from '../lib/note'
import { createEditedText } from './createEditedText'

const NOT_READ_ERROR = 'The note has not been read yet.'

/** How many times one save writes a note that keeps changing elsewhere. */
const MAX_WRITES = 4

function createCallQueue() {
  let lastCall: Promise<unknown> = Promise.resolve()
  return <T>(run: () => Promise<T>): Promise<T> => {
    const next = lastCall.then(run, run)
    lastCall = next
    return next
  }
}

/**
 * The note at `path`, which a rename changes: the prose being edited, and the version of it the core last gave. The
 * reads and writes run one at a time, and each starts from what the one before it left. A change from elsewhere is
 * merged into the edits.
 */
export function createOpenNote(
  notes: Pick<NoteApi, 'readNote' | 'writeNote'>,
  path: MaybeRef<string>,
) {
  const text = createEditedText()
  const runAfterLastCall = createCallQueue()
  const isReading = ref(true)
  let hasRead = false
  let isWriting = false
  let isRefreshPending = false

  async function readCurrent(): Promise<Result<null>> {
    const answer = await notes.readNote(toValue(path))
    if (!answer.ok) return answer
    text.applyRead(answer.value)
    hasRead = true
    return asValue(null)
  }

  /** Reads the note into `prose`, then again when it changed while it was being read. */
  async function read(): Promise<Result<null>> {
    isReading.value = true
    let answer: Result<null>
    try {
      answer = await runAfterLastCall(readCurrent)
    } finally {
      isReading.value = false
    }
    if (answer.ok && isRefreshPending) await refresh()
    return answer
  }

  /**
   * Reads the note again after it changed underneath, once the read under way is done. Edits not yet written are
   * merged with the change, and the text shown stays when the note cannot be read.
   */
  async function refresh(): Promise<void> {
    isRefreshPending = isReading.value
    if (isRefreshPending || !hasRead) return
    await runAfterLastCall(readCurrent)
  }

  async function writeProse(): Promise<Result<null>> {
    let against = text.getBaseline()
    for (let count = 1; ; count += 1) {
      const written = text.prose.value
      const answer = await notes.writeNote(toValue(path), written, against)
      if (answer.ok) {
        text.applyWrite(written, answer.value)
        return asValue(null)
      }
      if (count === MAX_WRITES) return answer
      const current = await notes.readNote(toValue(path))
      if (current.ok && text.isChanged(current.value)) {
        text.applyRead(current.value)
        against = text.getBaseline()
      } else if ('isMissing' in current && against !== null) {
        against = null
      } else {
        return answer
      }
    }
  }

  async function write(): Promise<Result<null>> {
    if (!hasRead) return asFailure(NOT_READ_ERROR)
    if (!text.hasEdits()) return asValue(null)
    isWriting = true
    try {
      return await writeProse()
    } finally {
      isWriting = false
    }
  }

  /**
   * Writes the edits against the version `read` gave, merged with a change from elsewhere; a note removed elsewhere
   * is made again. Refuses until a read has succeeded.
   */
  async function keep(): Promise<Result<null>> {
    if (isReading.value) return asFailure(NOT_READ_ERROR)
    return runAfterLastCall(write)
  }

  async function writeEdits(): Promise<Result<null>> {
    if (!text.hasEdits()) return asValue(null)
    const answer = await write()
    // The core ends the text with a line break, and the field shows the text it holds.
    if (answer.ok) runInBackground(refresh(), reportFailure)
    return answer
  }

  /** Writes the edits the core does not hold yet as `keep` does, and reads the note again. */
  async function keepEdits(): Promise<Result<null>> {
    if (!isWriting && !text.hasEdits()) return asValue(null)
    return runAfterLastCall(writeEdits)
  }

  return { prose: text.prose, isReading, read, refresh, keep, keepEdits }
}
