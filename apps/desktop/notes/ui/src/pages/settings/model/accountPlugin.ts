/**
 * The plugin that runs the restore, the link and the revoke at the account server, as the page of the identity turns it on.
 */
import { computed } from 'vue'
import type { PluginInfo, SettingsStore } from '@/entities/settings'
import type { AccountPlugin } from '@/entities/identity'

/** The permission of the plugin that runs the restore, the link and the revoke at the account server. */
const LINK_PERMISSION = 'identity:link'

const hasLinkPermission = (plugin: PluginInfo): boolean =>
  plugin.contributions?.some(
    (section) =>
      section.kind === 'permissions' && section.items.some((item) => item.text === LINK_PERMISSION),
  ) ?? false

export function createAccountPlugin(rest: SettingsStore): AccountPlugin {
  const findPlugin = () => rest.state.plugins.value.find(hasLinkPermission)
  return {
    isEnabled: computed(() => {
      const plugin = findPlugin()
      return plugin === undefined || rest.read.getCommittedSetting([plugin.id, 'enabled']) !== false
    }),
    enable: async () => {
      const plugin = findPlugin()
      if (plugin !== undefined) await rest.write.writeSetting([plugin.id, 'enabled'], true)
    },
  }
}
