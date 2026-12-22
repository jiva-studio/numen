import { onBeforeUnmount, ref, shallowRef } from 'vue'
import type { NoteApi } from '@/entities/note'
import { createNoteEditor, type NoteEditor } from '@/features/note-editor'

/**
 * The note open on the page: read when it opens and again when the vault reports it changed, shown read-only, and
 * written when the person is done editing it, then read again.
 * A note the core does not read is reported to `onError` and closed with `onClose`; a note it does not write stays
 * in editing, with the error reported. After `stop` the note stays drawn while the page slides away, and nothing its
 * pending calls answer reaches the page.
 */
export function useNotePage(notes: NoteApi, onError: (text: string) => void, onClose: () => void) {
  const editor = shallowRef<NoteEditor | null>(null)
  const isEditing = ref(false)

  let active: NoteEditor | null = null
  const isCurrent = (one: NoteEditor): boolean => active === one

  function open(path: string): void {
    isEditing.value = false
    const next: NoteEditor = createNoteEditor({
      notes,
      path,
      onError: (text) => {
        if (isCurrent(next)) onError(text)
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
   * a vault to be read again, does not say what changed. Edits not yet written stay.
   */
  function applyChange(paths: readonly string[]): void {
    if (active === null) return
    if (paths.length === 0 || paths.includes(active.path)) active.refresh()
  }

  onBeforeUnmount(() => {
    editor.value = null
    active = null
  })

  return {
    editor,
    isEditing,
    open,
    toggle,
    applyChange,
    stop: (): void => {
      isEditing.value = false
      active = null
    },
  }
}
