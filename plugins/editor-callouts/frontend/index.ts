import { definePlugin, type PluginContext } from '@numen/plugin-sdk'
import { callouts } from './callout'

export function activate(plugin: PluginContext): void {
  plugin.register.addEditorExtension?.({ id: 'callouts', extension: callouts })
}

export default definePlugin({ activate })
