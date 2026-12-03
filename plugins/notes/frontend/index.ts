/**
 * Frontend entrypoint of the notes plugin.
 */
import { createNamedIcon } from '@numen/ui'
import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import MarkdownNoteEditor from './ui/MarkdownNoteEditor.vue'
import { createNoteEditorView } from './ui/noteEditorView'
import { createWikilinkExtension, type WikilinkOption, type WikilinkOptions } from './lib/wikilinks'
import { createNoteEditorEnvironment } from './model/createNoteEditorEnvironment'
import { withEnvironment } from './ui/withEnvironment'

export { MarkdownNoteEditor, createWikilinkExtension }
export type { WikilinkOption, WikilinkOptions }

export function activate(plugin: PluginContext, host: HostServices): void {
  const environment = createNoteEditorEnvironment(plugin.settings, host.editor)

  plugin.register.tabKind({
    kind: 'note',
    component: withEnvironment(MarkdownNoteEditor, environment),
    title: 'Note',
    icon: createNamedIcon('file-text'),
  })

  if (host.vault.notes) plugin.register.view(createNoteEditorView(host.vault.notes, environment))
}

export function deactivate(): void {
  // Teardown hook
}

export default definePlugin({
  activate,
  deactivate,
})
