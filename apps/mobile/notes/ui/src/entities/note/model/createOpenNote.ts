import { ref, toValue, type MaybeRef } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { NoteApi, NoteBaseline, NoteRead } from '../lib/note'
import { createEditedText } from './createEditedText'

const NOT_READ_ERROR = 'The note has not been read yet.'

function createCallQueue() {
  let lastCall: Promise<unknown> = Promise.resolve()
  return <T>(run: () => Promise<T>): Promise<T> => {
    const next = lastCall.then(run, run)
    lastCall = next
    return next
  }
}

type NoteFiles = Pick<NoteApi, 'readNote' | 'writeNote'>

function createTextWriter(
  notes: NoteFiles,
  path: MaybeRef<string>,
  text: ReturnType<typeof createEditedText>,
) {
  async function send(prose: string, baseline: NoteBaseline | null) {
    const applyAnswer = text.startWrite(prose)
    const answer = await notes.writeNote(toValue(path), prose, baseline)
    applyAnswer(answer.ok ? answer.value : undefined)
    return answer
  }

  return async (canCreate: boolean): Promise<Result<null>> => {
    if (text.hasUnansweredText()) {
      const read = await notes.readNote(toValue(path))
      if (read.ok) text.applyReadAfterWrite(read.value)
      else if (!('isMissing' in read)) return read
    }
    const written = text.prose.value
    const baseline = text.getBaseline()
    const target = toValue(path)
    let answer = await send(written, baseline)
    if (canCreate && 'isMissing' in answer)
      answer = await send(written, toValue(path) === target ? null : baseline)
    return answer.ok ? asValue(null) : answer
  }
}

/**
 * The note at `path`, which a rename changes: the prose being edited, and the version of it the core last gave. The
 * reads and writes run one at a time, and each starts from what the one before it left. Edits stay as they are when the
 * note changes elsewhere: the core writes them and keeps the other version in a conflict copy.
 */
export function createOpenNote(notes: NoteFiles, path: MaybeRef<string>) {
  const text = createEditedText()
  const writeText = createTextWriter(notes, path, text)
  const runAfterLastCall = createCallQueue()
  const isReading = ref(true)
  let hasRead = false
  let isWriting = false
  let isRefreshPending = false

  async function readCurrent(): Promise<Result<NoteRead>> {
    const answer = await notes.readNote(toValue(path))
    if (!answer.ok) return answer
    text.applyRead(answer.value)
    hasRead = true
    return answer
  }

  async function readAgain(): Promise<void> {
    const answer = await readCurrent()
    if (answer.ok && text.isChanged(answer.value)) await write(false)
  }

  /** Reads the note into `prose`, then again when it changed while it was being read. */
  async function read(): Promise<Result<null>> {
    isReading.value = true
    let answer: Result<NoteRead>
    try {
      answer = await runAfterLastCall(readCurrent)
    } finally {
      isReading.value = false
    }
    if (!answer.ok) return answer
    if (isRefreshPending) await refresh()
    return asValue(null)
  }

  /**
   * Reads the note again after it changed underneath, once the read under way is done. Edits not yet written are
   * written when the text of the note changed, and the text shown stays when the note cannot be read or written.
   */
  async function refresh(): Promise<void> {
    isRefreshPending = isReading.value
    if (isRefreshPending || !hasRead) return
    await runAfterLastCall(readAgain)
  }

  async function write(canCreate: boolean): Promise<Result<null>> {
    if (!hasRead) return asFailure(NOT_READ_ERROR)
    if (!text.hasEdits()) return asValue(null)
    isWriting = true
    try {
      return await writeText(canCreate)
    } finally {
      isWriting = false
    }
  }

  /**
   * Writes the edits against the version `read` gave; a note removed elsewhere is made again. Refuses until a read has
   * succeeded.
   */
  async function keep(): Promise<Result<null>> {
    if (isReading.value) return asFailure(NOT_READ_ERROR)
    return runAfterLastCall(() => write(true))
  }

  /** Writes the edits as `keep` does, but a note that is missing at its path is an error and is not made again. */
  async function keepExisting(): Promise<Result<null>> {
    return runAfterLastCall(() => write(false))
  }

  async function writeEdits(): Promise<Result<null>> {
    if (!text.hasEdits()) return asValue(null)
    const answer = await write(true)
    // The core ends the text with a line break, and the field shows the text it holds.
    if (answer.ok) runInBackground(refresh(), reportFailure)
    return answer
  }

  /** Writes the edits the core does not hold yet as `keep` does, and reads the note again. */
  async function keepEdits(): Promise<Result<null>> {
    if (!isWriting && !text.hasEdits()) return asValue(null)
    return runAfterLastCall(writeEdits)
  }

  return {
    prose: text.prose,
    hasEdits: text.hasEdits,
    isReading,
    read,
    refresh,
    keep,
    keepExisting,
    keepEdits,
  }
}
