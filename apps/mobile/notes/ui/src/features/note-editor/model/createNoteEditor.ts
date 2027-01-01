import { toValue, type MaybeRef } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { asFailure, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createOpenNote, type NoteApi } from '@/entities/note'
import { formatCallClause } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { createPauseSaver } from './createPauseSaver'

export interface NoteEditorOptions {
  readonly notes: Pick<NoteApi, 'readNote' | 'writeNote' | 'openNote'>
  readonly path: MaybeRef<string>
  readonly timer: Timer
  readonly onRead?: (prose: string) => void
  readonly onFailure: (failure: ActionFailure) => void
  readonly onClose: () => void
}

/**
 * The note of the sheet: reading it when the sheet opens, which reports the error and closes when
 * the core refuses it, reading it again after it changed underneath, and writing it, which closes the sheet or reports
 * the error. `onRead` gets the text once the opened note is read. The edits are also written after a pause in typing;
 * an error of that write is not reported, and the edits stay for the next one. After `stop` no such write starts.
 */
export function createNoteEditor(options: NoteEditorOptions) {
  const session = options.notes.openNote?.(toValue(options.path))
  const note = session ?? createOpenNote(options.notes, options.path)
  const { prose, isReading } = note
  const reportFailed = createFailureReporter(options.onFailure)

  async function runCall(call: () => Promise<Result<null>>): Promise<Result<null>> {
    try {
      return await call()
    } catch (why) {
      return asFailure(formatCallClause(why))
    }
  }

  async function readNote(): Promise<void> {
    const answer = await runCall(() => note.read())
    if (answer.ok) {
      options.onRead?.(prose.value)
      return
    }
    reportFailed(t('note.notOpened'), answer.error)
    options.onClose()
  }

  const pauseSaver = createPauseSaver(options.timer, () =>
    runInBackground(
      runCall(() => note.keepExisting()),
      reportFailure,
    ),
  )

  async function refreshNote(): Promise<void> {
    await note.refresh()
    if (note.hasEdits() && !pauseSaver.isWaiting()) pauseSaver.schedule()
  }

  async function writeNote(): Promise<void> {
    pauseSaver.clear()
    const answer = await runCall(() => note.keep())
    if (!answer.ok) {
      reportFailed(t('note.notSaved'), answer.error)
      return
    }
    options.onClose()
  }

  /** Writes the edits and leaves the sheet open; resolves to false once the error of a failed write is reported. */
  async function saveEdits(): Promise<boolean> {
    pauseSaver.clear()
    const answer = await runCall(() => note.keepEdits())
    if (!answer.ok) reportFailed(t('note.notSaved'), answer.error)
    return answer.ok
  }

  function setProse(next: string): void {
    prose.value = next
    pauseSaver.schedule()
  }

  return {
    prose,
    isReading,
    setProse,
    open: () => runInBackground(readNote(), reportFailure),
    refresh: () => runInBackground(refreshNote(), reportFailure),
    saveEdits,
    save: () => runInBackground(writeNote(), reportFailure),
    stop: () => {
      pauseSaver.stop()
      session?.release()
    },
  }
}

export type NoteEditor = ReturnType<typeof createNoteEditor>
