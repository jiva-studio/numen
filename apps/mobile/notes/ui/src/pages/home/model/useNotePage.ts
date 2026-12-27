import { onBeforeUnmount, ref, shallowRef } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { VaultChangeEvent } from '@numen/plugin-host'
import type { NoteApi } from '@/entities/note'
import { followRenames } from '@/entities/vault'
import { createNoteEditor, type NoteEditor } from '@/features/note-editor'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useMountedNotes } from './useMountedNotes'
import { useNoteLeave } from './useNoteLeave'

/**
 * The note open on the page: read when it opens and again when the vault reports it changed, shown read-only, and
 * written after a pause in typing and when the person is done editing it, then read again. A note with no text opens
 * for editing. `leaving` writes its edits before the page is left. A note the core does not read is reported to
 * `onFailure` and closed with `onClose`; a note it does not write stays in editing, with the error reported unless the
 * write came after a pause. After `stop` the note stays drawn while the page slides away, and nothing its pending calls
 * answer reaches the page.
 */
export function useNotePage(
  notes: NoteApi,
  timer: Timer,
  onFailure: (failure: ActionFailure) => void,
  onClose: () => void,
) {
  const editor = shallowRef<NoteEditor | null>(null)
  const isEditing = ref(false)
  const mountedNotes = useMountedNotes(notes)

  let active: NoteEditor | null = null
  let activePath = ref('')
  const isCurrent = (one: NoteEditor): boolean => active === one

  /** Opens the note unless it is the one open, also under the new path a rename gave it. */
  function open(opened: string): void {
    if (active !== null && activePath.value === opened) return
    stop()
    const path = ref(opened)
    let hasOpened = false
    const next: NoteEditor = createNoteEditor({
      notes: mountedNotes,
      path,
      timer,
      onRead: (prose) => {
        if (!hasOpened && isCurrent(next)) isEditing.value = prose.trim() === ''
        hasOpened = true
      },
      onFailure: (failure) => {
        if (isCurrent(next)) onFailure(failure)
      },
      onClose: () => {
        if (!isCurrent(next)) return
        if (isEditing.value) {
          isEditing.value = false
          next.open()
        } else {
          onClose()
        }
      },
    })
    editor.value = next
    active = next
    activePath = path
    next.open()
  }

  /** Starts editing the note, or writes it when it is being edited. */
  function toggle(): void {
    const current = editor.value
    if (current === null || current.isReading.value) return
    if (isEditing.value) current.save()
    else isEditing.value = true
  }

  /**
   * Reads the open note again when `paths` names it, or names nothing: a stream of the changes that opens again, or
   * a vault to be read again, does not say what changed. A renamed note is read and written at its new path. Edits
   * not yet written stay and are written.
   */
  function applyChange(paths: readonly string[], renamed: VaultChangeEvent['renamed'] = []): void {
    if (active === null) return
    const previousPath = activePath.value
    followRenames({ paths, renamed }, [activePath])
    const path = activePath.value
    if (paths.length === 0 || paths.includes(path) || path !== previousPath) active.refresh()
  }

  function stop(): void {
    isEditing.value = false
    active?.stop()
    active = null
  }

  const { saveEdits, leaving } = useNoteLeave({
    getEditor: () => active,
    onGoBack: () => {
      stop()
      onClose()
    },
  })

  onBeforeUnmount(() => {
    editor.value = null
    stop()
  })

  return { editor, isEditing, open, toggle, applyChange, saveEdits, leaving, stop }
}
