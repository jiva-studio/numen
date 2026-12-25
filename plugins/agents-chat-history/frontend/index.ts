import { definePlugin, type PluginContext } from '@numen/plugin-sdk'
import RetentionPanel from './ui/RetentionPanel.vue'

export function activate(plugin: PluginContext): void {
  plugin.register.addSettingsView({ id: 'retention', component: RetentionPanel })
}

export default definePlugin({ activate })
