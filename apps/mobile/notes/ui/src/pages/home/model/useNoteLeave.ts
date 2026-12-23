import { onBeforeUnmount, onMounted } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { NoteEditor } from '@/features/note-editor'
import { watchScreenHidden } from '@/shared/api/screen'

/** The note open now, if any, and `onGoBack`, which closes its page. */
interface NoteLeaveDeps {
  readonly getEditor: () => NoteEditor | null
  readonly onGoBack: () => void
}

/**
 * Writes the edits of the open note before its page is left, and when the phone hides the app, which leaves the note
 * open. Nothing is written once the screen is unmounted: the core can show another vault by then.
 */
export function useNoteLeave(deps: NoteLeaveDeps) {
  let lastRequest = 0
  let stopScreenWatch = (): void => undefined

  /** Writes the edits of the open note, which stays as it is, and resolves to whether none is left unwritten. */
  const saveEdits = (): Promise<boolean> => deps.getEditor()?.saveEdits() ?? Promise.resolve(true)

  /**
   * Writes the edits, also those typed during the write. Resolves to whether the page can be left: not when an edit
   * cannot be written, and not when the person asked to leave again meanwhile.
   */
  async function save(): Promise<boolean> {
    lastRequest += 1
    const request = lastRequest
    let written: string | undefined
    for (let editor = deps.getEditor(); editor; editor = deps.getEditor()) {
      if (editor.prose.value === written) break
      written = editor.prose.value
      if (!(await saveEdits())) return false
    }
    return request === lastRequest
  }

  async function saveAndGoBack(): Promise<void> {
    if (await save()) deps.onGoBack()
  }

  onMounted(() => {
    stopScreenWatch = watchScreenHidden(() => runInBackground(saveEdits(), reportFailure))
  })
  onBeforeUnmount(() => stopScreenWatch())

  return {
    saveEdits,
    leaving: { save, goBack: (): void => runInBackground(saveAndGoBack(), reportFailure) },
  }
}
