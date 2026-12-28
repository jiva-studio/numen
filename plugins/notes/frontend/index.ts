/**
 * Frontend entrypoint of the notes plugin.
 */
import { createNamedIcon } from '@numen/ui'
import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import MarkdownNoteEditor from './ui/MarkdownNoteEditor.vue'
import { createNoteEditorView } from './ui/noteEditorView'
import { t } from './lib/t'
import { createWikilinkExtension, type WikilinkOption, type WikilinkOptions } from './lib/wikilinks'
import { createNoteEditorEnvironment } from './model/createNoteEditorEnvironment'
import { withEnvironment } from './ui/withEnvironment'

export { MarkdownNoteEditor, createWikilinkExtension }
export type { WikilinkOption, WikilinkOptions }

export function activate(plugin: PluginContext, host: HostServices): void {
  const environment = createNoteEditorEnvironment(plugin.settings, host.editor)

  plugin.register.addTabKind({
    kind: 'note',
    component: withEnvironment(MarkdownNoteEditor, environment),
    get title() {
      return t('note.title')
    },
    icon: createNamedIcon('file-text'),
  })

  plugin.register.addView(createNoteEditorView(environment))
}

export function deactivate(): void {
  // Teardown hook
}

export default definePlugin({
  activate,
  deactivate,
})
