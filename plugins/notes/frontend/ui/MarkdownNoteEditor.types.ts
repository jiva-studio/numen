import type { Extension } from '@codemirror/state'
import type { NoteTabState } from '@numen/plugin-sdk'
import type { NoteEditorEnvironment } from '../model/createNoteEditorEnvironment'

export interface MarkdownNoteEditorProps {
  readonly modelValue?: string
  readonly path?: string
  readonly errorMessage?: string
  readonly isReadOnly?: boolean
  readonly extensions?: Extension | readonly Extension[] | undefined
  readonly state?: NoteTabState | undefined
  readonly tabSize?: number | undefined
  readonly environment?: NoteEditorEnvironment | undefined
}
