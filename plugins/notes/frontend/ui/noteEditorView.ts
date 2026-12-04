/**
 * The view of the `note-editor` capability: one note of the vault, edited in the live editor over
 * the host's store of the note.
 */
import { defineComponent, h, type PropType } from 'vue'
import { NOTE_EDITOR, type NoteEditorViewProps, type ViewRegistration } from '@numen/plugin-sdk'
import MarkdownNoteEditor from './MarkdownNoteEditor.vue'
import type { NoteEditorEnvironment } from '../model/createNoteEditorEnvironment'

export function createNoteEditorView(environment: NoteEditorEnvironment): ViewRegistration {
  return {
    capability: NOTE_EDITOR,
    component: defineComponent({
      name: 'NoteEditorView',
      props: {
        context: { type: Object as PropType<NoteEditorViewProps['context']>, required: true },
        state: { type: Object as PropType<NoteEditorViewProps['state']>, required: true },
      },
      setup(props) {
        return () => h(MarkdownNoteEditor, { state: props.state, environment })
      },
    }),
  }
}
