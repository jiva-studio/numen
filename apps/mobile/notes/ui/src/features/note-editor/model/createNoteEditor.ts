import type { MaybeRef } from 'vue'
import { asFailure, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createOpenNote, type NoteApi } from '@/entities/note'
import { formatCallClause } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { WORDS } from '../words'

export interface NoteEditorOptions {
  readonly notes: Pick<NoteApi, 'readNote' | 'writeNote'>
  readonly path: MaybeRef<string>
  readonly onRead?: (prose: string) => void
  readonly onFailure: (failure: ActionFailure) => void
  readonly onClose: () => void
}

/**
 * The note of the sheet: reading it when the sheet opens, which reports the error and closes when
 * the core refuses it, reading it again after it changed underneath, and writing it, which closes the sheet or reports
 * the error. `onRead` gets the text once the opened note is read.
 */
export function createNoteEditor(options: NoteEditorOptions) {
  const { prose, isReading, read, refresh, keep, keepEdits } = createOpenNote(
    options.notes,
    options.path,
  )
  const reportFailed = createFailureReporter(options.onFailure)

  async function runCall(call: () => Promise<Result<null>>): Promise<Result<null>> {
    try {
      return await call()
    } catch (why) {
      return asFailure(formatCallClause(why))
    }
  }

  async function readNote(): Promise<void> {
    const answer = await runCall(read)
    if (answer.ok) {
      options.onRead?.(prose.value)
      return
    }
    reportFailed(WORDS.notOpened, answer.error)
    options.onClose()
  }

  async function writeNote(): Promise<void> {
    const answer = await runCall(keep)
    if (!answer.ok) {
      reportFailed(WORDS.notSaved, answer.error)
      return
    }
    options.onClose()
  }

  /** Writes the edits and leaves the sheet open; resolves to false once the error of a failed write is reported. */
  async function saveEdits(): Promise<boolean> {
    const answer = await runCall(keepEdits)
    if (!answer.ok) reportFailed(WORDS.notSaved, answer.error)
    return answer.ok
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
