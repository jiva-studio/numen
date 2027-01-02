import { Facet, type ChangeDesc, type EditorState, type Extension } from '@codemirror/state'
import type { WidgetType } from '@codemirror/view'
import type { SyntaxNode } from '@lezer/common'
import type { MarkdownExtension } from '@lezer/markdown'
import type { Disposable } from './types'

// A renderer receives the written node and, for fenced code, the contents without the fence.
export interface EditorRenderInput {
  readonly source: string
  readonly text: string
  readonly path: string
  readonly language: string
  readonly isReadOnly: boolean
}

interface EditorHandler {
  readonly node: string
  readonly language?: string
  readonly display: 'inline' | 'block'
  readonly canRender?: (input: EditorRenderInput) => boolean
}

export interface EditorRenderer extends EditorHandler {
  readonly render: (
    input: EditorRenderInput,
    element: HTMLElement,
    signal: AbortSignal,
  ) => void | Disposable | Promise<void | Disposable>
}

export interface EditorWidget extends EditorHandler {
  readonly create: (state: EditorState, node: SyntaxNode) => WidgetType
  readonly map?: (widget: WidgetType, changes: ChangeDesc) => WidgetType
  readonly isPersistent?: boolean
}

// The manifest declares the id in contributes.editor.extensions. Widgets and CodeMirror
// extensions require vault:write. Syntax and renderers can run with vault:read.
export interface EditorExtensionRegistration {
  readonly id: string
  readonly extension?: Extension
  readonly syntax?: MarkdownExtension
  readonly renderers?: readonly EditorRenderer[]
  readonly widgets?: readonly EditorWidget[]
}

// EditorExtensionEntry is a registered extension with the plugin that added it.
export interface EditorExtensionEntry extends EditorExtensionRegistration {
  readonly pluginId: string
}

// EditorExtensionHost is how the note editor reads the extensions plugins add.
export interface EditorExtensionHost {
  // The extensions that are on, in the order they were registered.
  get(this: void): readonly EditorExtensionEntry[]
  // Calls the handler whenever an extension is registered, disposed or switched off after a failure.
  onChange(this: void, handler: (entries: readonly EditorExtensionEntry[]) => void): Disposable
  // Switches an extension off for the rest of the session after it failed in the editor, and reports
  // the error under the plugin that registered it. An entry that is not registered is ignored.
  fail(this: void, entry: EditorExtensionEntry, error: unknown): void
  // A syntax conflict leaves the registration available when the first owner is removed.
  reportConflict?(this: void, entry: EditorExtensionEntry, error: Error): void
}

// EditorExtensionRegistry keeps the extensions plugins register and tells the editor which are on.
export interface EditorExtensionRegistry extends EditorExtensionHost {
  registerEditorExtension(
    this: void,
    pluginId: string,
    registration: EditorExtensionRegistration,
  ): Disposable
}

// editorNotePath is the path of the note an editor holds, which the editor provides to the extensions
// plugins add; it is empty where the editor holds no note of the vault.
export const editorNotePath = Facet.define<string, string>({
  combine: (values) => values[0] ?? '',
})

// An extension drawing its own decorations follows the editor's preview mode.
export const editorLivePreview = Facet.define<boolean, boolean>({
  combine: (values) => values[0] ?? true,
})
