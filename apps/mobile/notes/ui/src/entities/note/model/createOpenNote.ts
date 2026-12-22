import { ref } from 'vue'
import { asFailure, type Result } from '@numen/result'
import type { NoteApi, NoteBaseline, NoteRead } from '../lib/note'

const NOT_READ_ERROR = 'The note has not been read yet.'

/** The note at `path`: the prose being edited, and the version of it the core last gave. */
export function createOpenNote(notes: Pick<NoteApi, 'readNote' | 'writeNote'>, path: string) {
  const prose = ref('')
  const isReading = ref(true)
  let hasRead = false
  let readProse = ''
  let lastRead = 0
  let isRefreshPending = false
  let baseline: NoteBaseline | null = null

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
      const answer = await notes.readNote(path)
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
    const answer = await notes.readNote(path)
    if (answer.ok && asked === lastRead && !hasEdits()) applyRead(answer.value)
  }

  /** Writes `prose` against the version `read` gave; refuses until a read has succeeded. */
  async function keep(): Promise<Result<null>> {
    if (isReading.value || !hasRead) return asFailure(NOT_READ_ERROR)
    return notes.writeNote(path, prose.value, baseline)
  }

  return { prose, isReading, read, refresh, keep }
}
