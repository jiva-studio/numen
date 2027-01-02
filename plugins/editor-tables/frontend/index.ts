import { definePlugin, type PluginContext } from '@numen/plugin-sdk'
import { tableExtension } from './table'

export function activate(plugin: PluginContext): void {
  if (!plugin.register.addEditorExtension) throw new Error('Tables require editor extensions')
  plugin.register.addEditorExtension(tableExtension)
}

export default definePlugin({ activate })
