import { shallowRef, type Ref } from 'vue'
import type { EditorExtensionHost, EditorSettings, PluginSettings } from '@numen/plugin-sdk'
import { createPluginExtensions, type PluginExtensions } from './pluginExtensions'

/** What an editor of a note reads of the window: its editor settings and the extensions of the other plugins. */
export interface NoteEditorEnvironment {
  /** The editor settings of the application, undefined until the window has loaded them. */
  readonly preferences: Readonly<Ref<EditorSettings | undefined>>
  readonly extensions: PluginExtensions
}

/** The environment of the editors of the plugin: it follows the editor settings and the extensions the host lists. */
export function createNoteEditorEnvironment(
  settings: Pick<PluginSettings, 'getEditor' | 'onEditorChange'>,
  editor: EditorExtensionHost | undefined,
): NoteEditorEnvironment {
  const preferences = shallowRef<EditorSettings | undefined>(settings.getEditor())
  settings.onEditorChange((next) => {
    preferences.value = next
  })
  return { preferences, extensions: createPluginExtensions(editor) }
}
