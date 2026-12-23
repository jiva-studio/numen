import type { MaybeRef } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { createOpenNote, type NoteApi } from '@/entities/note'
import { formatError } from '@/shared/api/errors'

export interface NoteEditorOptions {
  readonly notes: Pick<NoteApi, 'readNote' | 'writeNote'>
  readonly path: MaybeRef<string>
  readonly onError: (message: string) => void
  readonly onClose: () => void
}

/**
 * The note of the sheet: reading it when the sheet opens, which reports the error and closes when
 * the core refuses it, reading it again after it changed underneath, and writing it, which closes the sheet or reports
 * the error.
 */
export function createNoteEditor(options: NoteEditorOptions) {
  const { prose, isReading, read, refresh, keep, keepEdits } = createOpenNote(
    options.notes,
    options.path,
  )

  async function readNote(): Promise<void> {
    const answer = await read()
    if (answer.ok) return
    options.onError(answer.error)
    options.onClose()
  }

  async function writeNote(): Promise<void> {
    const answer = await keep()
    if (!answer.ok) {
      options.onError(answer.error)
      return
    }
    options.onClose()
  }

  /** Writes the edits and leaves the sheet open; resolves to false once the error of a failed write is reported. */
  async function saveEdits(): Promise<boolean> {
    try {
      const answer = await keepEdits()
      if (!answer.ok) options.onError(answer.error)
      return answer.ok
    } catch (why) {
      options.onError(formatError(why))
      return false
    }
  }

  function setProse(next: string): void {
    prose.value = next
  }

  return {
    prose,
    isReading,
    setProse,
    open: () => runInBackground(readNote(), reportFailure),
    refresh: () => runInBackground(refresh(), reportFailure),
    saveEdits,
    save: () => runInBackground(writeNote(), reportFailure),
  }
}

export type NoteEditor = ReturnType<typeof createNoteEditor>
