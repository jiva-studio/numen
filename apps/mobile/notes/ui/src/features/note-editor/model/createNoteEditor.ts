import { reportFailure, runInBackground } from '@numen/ui'
import { createOpenNote, type NoteApi } from '@/entities/note'

export interface NoteEditorOptions {
  readonly notes: Pick<NoteApi, 'readNote' | 'writeNote'>
  readonly path: string
  readonly onError: (message: string) => void
  readonly onClose: () => void
}

/**
 * The note of the sheet: reading it when the sheet opens, which reports the error and closes when
 * the core refuses it, and writing it, which closes the sheet or reports the error.
 */
export function createNoteEditor(options: NoteEditorOptions) {
  const { prose, isReading, read, keep } = createOpenNote(options.notes, options.path)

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

  function setProse(next: string): void {
    prose.value = next
  }

  return {
    prose,
    isReading,
    setProse,
    open: () => runInBackground(readNote(), reportFailure),
    save: () => runInBackground(writeNote(), reportFailure),
  }
}

export type NoteEditor = ReturnType<typeof createNoteEditor>
