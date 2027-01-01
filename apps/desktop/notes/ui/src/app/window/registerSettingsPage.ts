/**
 * The settings of the window as a kind of tab, opened when a part asks for them.
 */
import type { Ref } from 'vue'
import type { CommandsHost, PluginHost } from '@numen/plugin-host'
import type { WindowTabs } from '@/entities/tab'
import type { ShortcutSettings } from '@/features/hotkeys'
import { createSettingsPage } from '@/pages/settings'
import type { createWindowSettings } from '@/features/settings-commands'
import type { PluginHealthItem } from '@/entities/plugin'
import type { createSlotGroups, createSlotPointReader } from '@/features/plugin-host'
import type { WindowFoundation } from './createWindowFoundation'

/** What the settings page reads of the foundation. */
type SettingsPageFoundation = Pick<
  WindowFoundation,
  'api' | 'rest' | 'connections' | 'log' | 'frame' | 'settingsRequests'
>

/** What the settings page of the window is made from. */
export interface SettingsPageDeps {
  readonly shortcuts?: ShortcutSettings | undefined
  readonly foundation: SettingsPageFoundation
  readonly windowSettings: Pick<ReturnType<typeof createWindowSettings>, 'appearance'>
  readonly windowTabs: WindowTabs
  readonly plugins: SettingsPagePlugins
}

/** What the settings page reads of the plugins: their settings views, their health items and the commands they run. */
interface SettingsPagePlugins {
  readonly host: Pick<PluginHost, 'registered'>
  readonly health: Readonly<Ref<readonly PluginHealthItem[]>>
  readonly commands: Pick<CommandsHost, 'getIds' | 'run'>
  readonly getSlotGroups?: ReturnType<typeof createSlotGroups>
  readonly getSlotPoint?: ReturnType<typeof createSlotPointReader> | undefined
}

/** Makes the settings page, registers its kinds of tab, and opens it when it is asked for. */
export function registerSettingsPage(deps: SettingsPageDeps): void {
  const { foundation, plugins, windowTabs } = deps
  const { api, frame } = foundation
  const isPluginEnabled = (pluginId: string): boolean =>
    foundation.rest.read.getCommittedSetting([pluginId, 'enabled']) !== false
  const settingsPage = createSettingsPage({
    api: {
      settings: api.configuration.settings,
      license: api.configuration.license,
      identity: api.configuration.identity,
      keyFile: api.configuration.keyFile,
      listFiles: api.vault.file.listFiles,
      listCatalog: api.plugins.listCatalog,
      processes: api.plugins.processes,
      readReadme: api.plugins.readReadme,
      readAudits: api.plugins.readAudits,
      readReport: api.plugins.readReport,
      listRowOptions: api.configuration.connection.listRowOptions,
      vectorRecipes: api.configuration.vectorRecipes,
    },
    rest: foundation.rest,
    connections: foundation.connections,
    appearance: deps.windowSettings.appearance,
    log: foundation.log,
    windowTabs,
    getPlatform: () => frame.platform.value,
    plugins: {
      shortcuts: deps.shortcuts,
      getSettingsViews: plugins.host.registered.getSettingsViews,
      ...(plugins.getSlotGroups ? { getSlotGroups: plugins.getSlotGroups } : {}),
      getSlotPoint: plugins.getSlotPoint,
      health: { items: plugins.health, commands: plugins.commands, isPluginEnabled },
    },
  })
  foundation.settingsRequests.subscribe(settingsPage.configured.openSettings)
  windowTabs.kinds.registerKinds(settingsPage.kinds)
}
