import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import type { NoteApi } from '@/entities/note'
import { createNoteEditor, type NoteEditor } from '@/features/note-editor'

/**
 * The note open on the page: read when it opens, shown read-only, and written when the person is done editing it, then read again.
 * A note the core does not read is reported to `onError` and closed with `onClose`; a note it does not write stays
 * in editing, with the error reported. After `stop` the note stays drawn while the page slides away, and nothing its
 * pending calls answer reaches the page.
 */
export function useNotePage(notes: NoteApi, onError: (text: string) => void, onClose: () => void) {
  const editor = shallowRef<NoteEditor | null>(null)
  const isEditing = ref(false)

  let active: NoteEditor | null = null
  const isCurrent = (one: NoteEditor): boolean => active === one

  /** Opens the note at `path`; with `isNew` it goes into editing once it is read. */
  function open(path: string, isNew = false): void {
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
    if (!isNew) return
    const stopWaiting = watch(
      next.isReading,
      (isReading) => {
        if (isReading) return
        if (isCurrent(next)) isEditing.value = true
        stopWaiting()
      },
      { flush: 'sync' },
    )
  }

  /** Starts editing the note, or writes it when it is being edited. */
  function toggle(): void {
    const current = editor.value
    if (current === null || current.isReading.value) return
    if (isEditing.value) current.save()
    else isEditing.value = true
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
    stop: (): void => {
      isEditing.value = false
      active = null
    },
  }
}
