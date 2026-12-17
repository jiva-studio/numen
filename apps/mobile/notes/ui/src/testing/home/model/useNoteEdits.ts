import { ref } from 'vue'

/** The prose of the notes as edited on this screen, and the note being edited now with its draft. */
export function useNoteEdits() {
  const edits = ref<Readonly<Record<string, string>>>({})
  const isEditing = ref(false)
  const draft = ref('')

  const getBody = (path: string, saved: string): string => edits.value[path] ?? saved

  return {
    isEditing,
    draft,
    getBody,
    /** Starts editing the note at `path`, or keeps the draft as its prose when it is being edited. */
    toggle: (path: string, saved: string): void => {
      if (isEditing.value) edits.value = { ...edits.value, [path]: draft.value }
      else draft.value = getBody(path, saved)
      isEditing.value = !isEditing.value
    },
    stop: (): void => {
      isEditing.value = false
    },
  }
}
