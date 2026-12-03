import { defineComponent, h, type PropType } from 'vue'
import { createNoteEditor, type Core } from '@/entities/core'
import NoteSheet from '../ui/NoteSheet/NoteSheet.vue'

/** The sheet of a note with the editor behind it, as the vault page makes them. */
export const NoteHarness = defineComponent({
  name: 'NoteHarness',
  props: {
    core: { type: Object as PropType<Core>, required: true },
    path: { type: String, required: true },
  },
  emits: ['close', 'error'],
  setup(props, { emit }) {
    const editor = createNoteEditor({
      core: props.core,
      path: props.path,
      onError: (message) => emit('error', message),
      onClose: () => emit('close'),
    })
    editor.open()
    return () =>
      h(NoteSheet, {
        path: props.path,
        prose: editor.prose.value,
        isReading: editor.isReading.value,
        onChange: editor.setProse,
        onKeep: editor.save,
        onClose: () => emit('close'),
      })
  },
})
