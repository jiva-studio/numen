import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import { createEmbed, embedTheme } from './embed'

export function activate(plugin: PluginContext, host: HostServices): void {
  plugin.register.addEditorExtension?.({
    id: 'embeds',
    widgets: [createEmbed(host)],
    extension: embedTheme,
  })
}

export default definePlugin({ activate })
