import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import type { NoteApi } from '@/entities/note'
import { createNoteEditor, type NoteEditor } from '@/features/note-editor'
import { formatError } from '@/shared/api/errors'

/**
 * The note being written, opened first on the opening note of the vault, the note opened last, and the editor of
 * the note being written.
 * Reads the opening note once `getNotes()` returns a client; failures are reported as `errorMessage`.
 */
export function useVault(getNotes: () => NoteApi | null) {
  const errorMessage = ref('')

  /** The note being written, and nothing while none is. */
  const editingPath = ref<string | null>(null)

  /** The note opened last, kept once it is closed, and nothing while none was opened. */
  const lastPath = ref<string | null>(null)

  /** The reading and the writing of the note being written. */
  const editor = shallowRef<NoteEditor | undefined>(undefined)

  let latestLoad: object | undefined

  watch(
    getNotes,
    async (notes) => {
      if (notes === null) return
      const mine = {}
      latestLoad = mine
      try {
        const path = await notes.getOpeningPath()
        if (mine !== latestLoad) return
        editingPath.value = path
      } catch (why) {
        if (mine === latestLoad) errorMessage.value = formatError(why)
      }
    },
    { immediate: true },
  )

  watch(editingPath, (path) => {
    if (path !== null) lastPath.value = path
  })

  watch([getNotes, editingPath], ([notes, path]) => {
    if (notes === null || path === null) {
      editor.value = undefined
      return
    }
    const isCurrent = (): boolean => editor.value === noteEditor
    const noteEditor: NoteEditor = createNoteEditor({
      notes,
      path,
      onError: (message) => {
        if (isCurrent()) errorMessage.value = message
      },
      onClose: () => {
        if (isCurrent()) editingPath.value = null
      },
    })
    editor.value = noteEditor
    noteEditor.open()
  })

  onBeforeUnmount(() => {
    latestLoad = undefined
  })

  return { errorMessage, editingPath, lastPath, editor }
}
