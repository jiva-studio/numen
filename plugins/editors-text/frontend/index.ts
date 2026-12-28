/**
 * Frontend entrypoint of the Text Editor plugin: the reader of plain text files and of Markdown files
 * that are not notes.
 */
import { defineComponent, h, shallowRef, type PropType } from 'vue'
import { createNamedIcon } from '@numen/ui'
import {
  asFailure,
  definePlugin,
  type EditorSettings,
  type FileFailure,
  type HostServices,
  type PluginContext,
  type ReaderTabState,
} from '@numen/plugin-sdk'
import { TextEditor, type TextEditorDeps } from './editor'
import { t } from './lib/t'

const READER = 'text'

/** The files of a window that lends the plugin none: no file is read, so none is written. */
const NO_FILES: TextEditorDeps['files'] = {
  readText: () => Promise.resolve(asFailure<FileFailure>('unreachable')),
  writeText: () => Promise.resolve(asFailure<FileFailure>('unreachable')),
}

const createReaderTab = (deps: TextEditorDeps) =>
  defineComponent({
    name: 'TextEditorTab',
    props: { state: { type: Object as PropType<ReaderTabState>, required: true } },
    setup: (props) => () => h(TextEditor, { state: props.state, deps }),
  })

export function activate(plugin: PluginContext, host: HostServices): void {
  const settings = shallowRef<EditorSettings | undefined>(plugin.settings.getEditor())
  plugin.settings.onEditorChange((next) => {
    settings.value = next
  })
  plugin.register.addReader({
    id: READER,
    component: createReaderTab({
      files: host.vault.files ?? NO_FILES,
      buffers: host.vault.buffers,
      events: host.events,
      settings,
    }),
    get title() {
      return t('editor.title')
    },
    icon: createNamedIcon('file-type'),
  })
}

export function deactivate(): void {
  // Teardown hook
}

export default definePlugin({
  activate,
  deactivate,
})
