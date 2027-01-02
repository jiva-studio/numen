import { ref, toValue, type MaybeRef, type Ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { t } from '@/shared/lib/t'
import type { NoteApi, NoteBaseline, NoteRead } from '../lib/note'
import { createEditedText } from './createEditedText'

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
  missingError: Ref<string>,
) {
  async function send(prose: string, baseline: NoteBaseline | null) {
    const applyAnswer = text.startWrite(prose)
    const answer = await notes.writeNote(toValue(path), prose, baseline)
    applyAnswer(answer.ok ? answer.value : undefined)
    return answer
  }

  async function checkRecreation(canCreate: boolean): Promise<Result<null>> {
    if (!canCreate) return asFailure(missingError.value)
    const current = await notes.readNote(toValue(path))
    if (current.ok) {
      const previous = text.getBaseline().stamp
      const sameFile = previous && previous.hash === current.value.stamp?.hash
      return sameFile && !text.isChanged(current.value)
        ? asValue(null)
        : asFailure(t('errors.changedOutside'))
    }
    return 'isMissing' in current ? asValue(null) : current
  }

  return async (canCreate: boolean): Promise<Result<null>> => {
    if (missingError.value) {
      const check = await checkRecreation(canCreate)
      if (!check.ok) return check
    }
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
export function createOpenNote(notes: NoteFiles, path: MaybeRef<string>, missingError = ref('')) {
  const text = createEditedText()
  const writeText = createTextWriter(notes, path, text, missingError)
  const runAfterLastCall = createCallQueue()
  const isReading = ref(true)
  let hasRead = false
  let isWriting = false
  let isRefreshPending = false
  let lastPath = toValue(path)

  async function readCurrent(discardEdits = false): Promise<Result<NoteRead>> {
    const target = toValue(path)
    if (target !== lastPath) missingError.value = ''
    lastPath = target
    if (missingError.value && !discardEdits) return asFailure(missingError.value)
    const answer = await notes.readNote(target)
    if (!answer.ok) {
      if ('isMissing' in answer && hasRead && text.hasEdits()) missingError.value = answer.error
      return answer
    }
    missingError.value = ''
    text.applyRead(answer.value, discardEdits)
    hasRead = true
    return answer
  }

  async function readAgain(): Promise<void> {
    const answer = await readCurrent()
    if (answer.ok && text.isChanged(answer.value)) await write(false)
  }

  /** Reads the note into `prose`, then again when it changed while it was being read. */
  async function read(options?: { discardEdits: true }): Promise<Result<null>> {
    isReading.value = true
    let answer: Result<NoteRead>
    try {
      answer = await runAfterLastCall(() => readCurrent(options?.discardEdits))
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
    if (!hasRead) return asFailure(t('note.notRead'))
    if (!text.hasEdits()) return asValue(null)
    isWriting = true
    try {
      const answer = await writeText(canCreate)
      if (answer.ok) missingError.value = ''
      else if ('isMissing' in answer) missingError.value = answer.error
      return answer
    } finally {
      isWriting = false
    }
  }

  /**
   * Writes the edits against the version `read` gave; a note removed elsewhere is made again. Refuses until a read has
   * succeeded.
   */
  async function keep(): Promise<Result<null>> {
    if (isReading.value) return asFailure(t('note.notRead'))
    return runAfterLastCall(() => write(true))
  }

  /** Writes the edits as `keep` does, but a note that is missing at its path is an error and is not made again. */
  async function keepExisting(): Promise<Result<null>> {
    return runAfterLastCall(() => write(false))
  }

  /** Writes the edits the core does not hold yet as `keep` does, also while the note is being read. */
  async function keepEdits(): Promise<Result<null>> {
    if (!isWriting && !text.hasEdits()) return asValue(null)
    return runAfterLastCall(() => write(true))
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
