import { onMounted, ref, shallowRef, watch } from 'vue'
import { createNoteEditor, startCore, type Core, type NoteEditor } from '@/entities/core'
import { formatError } from '@/shared/api/errors'

/**
 * The core the page started and the note it opens on. A failure to start the core or to read the
 * opening note is reported as `errorMessage`.
 */
export function useVault() {
  const core = ref<Core | null>(null)
  const errorMessage = ref('')

  /** The note the vault opens on, and nothing while it has none. */
  const openingPath = ref<string | null>(null)

  /** The note being written, and nothing while none is. */
  const editingPath = ref<string | null>(null)

  /** The reading and the writing of the note being written. */
  const editor = shallowRef<NoteEditor | undefined>(undefined)

  watch(editingPath, (path) => {
    const started = core.value
    if (started === null || path === null) {
      editor.value = undefined
      return
    }
    const isCurrent = (): boolean => editor.value === noteEditor
    const noteEditor: NoteEditor = createNoteEditor({
      core: started,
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

  onMounted(async () => {
    try {
      const started = await startCore()
      core.value = started
      openingPath.value = await started.getOpeningPath()
      editingPath.value = openingPath.value
    } catch (why) {
      errorMessage.value = formatError(why)
    }
  })

  return { core, errorMessage, openingPath, editingPath, editor }
}
