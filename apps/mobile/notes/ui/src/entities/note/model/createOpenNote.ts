import { ref } from 'vue'
import { asFailure, type Result } from '@numen/result'
import type { NoteApi, NoteBaseline } from '../lib/note'

const NOT_READ_ERROR = 'The note has not been read yet.'

/** The note at `path`: the prose being edited, and the version of it the core last gave. */
export function createOpenNote(notes: Pick<NoteApi, 'readNote' | 'writeNote'>, path: string) {
  const prose = ref('')
  const isReading = ref(true)
  let hasRead = false
  let baseline: NoteBaseline | null = null

  /** Reads the note into `prose`. */
  async function read(): Promise<Result<null>> {
    isReading.value = true
    try {
      const answer = await notes.readNote(path)
      if (!answer.ok) return answer
      prose.value = answer.value.prose
      baseline = answer.value.stamp
        ? { prose: answer.value.prose, stamp: answer.value.stamp }
        : null
      hasRead = true
      return { ok: true, value: null }
    } finally {
      isReading.value = false
    }
  }

  /** Writes `prose` against the version `read` gave; refuses until a read has succeeded. */
  async function keep(): Promise<Result<null>> {
    if (isReading.value || !hasRead) return asFailure(NOT_READ_ERROR)
    return notes.writeNote(path, prose.value, baseline)
  }

  return { prose, isReading, read, keep }
}
