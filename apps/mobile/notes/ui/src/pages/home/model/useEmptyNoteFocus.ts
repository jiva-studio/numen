import { nextTick, shallowRef, watch } from 'vue'
import type { NoteTabState } from '@numen/plugin-host'

type AttachEditor = NonNullable<NoteTabState['attachEditor']>

/** Gives the keyboard to the attached editor when a note with no text starts to be edited. */
export function useEmptyNoteFocus(isEditing: () => boolean, getProse: () => string) {
  const editor = shallowRef<Parameters<AttachEditor>[0]>(null)

  watch(
    () => (isEditing() ? editor.value : null),
    async (edited) => {
      if (!edited || getProse().trim() !== '') return
      await nextTick()
      edited.focus?.()
    },
    { flush: 'post' },
  )

  const attachEditor: AttachEditor = (next) => {
    editor.value = next
  }
  return { attachEditor }
}
