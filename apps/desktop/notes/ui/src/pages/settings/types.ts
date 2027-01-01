/**
 * The settings tab, and its contents.
 *
 * It holds nothing of its own: the window already keeps every setting it can
 * write, and this is a second way to the same values. A row here and the
 * command of the same name in the palette go through one piece of code.
 */
import type { Ref } from 'vue'
import type { ProcessHost } from '@numen/plugin-host'
import type { ShortcutSettings } from '@/features/hotkeys'
import type { AuditAnswer, CatalogEntry, PluginHealthItem, ReportAnswer } from '@/entities/plugin'
import type { InstallationConnections } from '@/features/connection-settings'
import type {
  IdentityView,
  InstallationSettings,
  MarkedSetting,
  PluginFieldsHost,
  SlotGroup,
} from '@/features/plugin-settings'
import type { IdentityCalls } from '@/features/identity-settings'
import type { KeyFileStore } from '@/entities/key-file'
import type { AccountPlugin } from '@/entities/identity'
import type { DeviceCalls } from '@/features/identity-link'
import type { InstallationLicenses } from '@/features/license-settings'
import type { VectorRecipesApi } from '@/features/vector-recipes'
import type { PluginInfo, PluginSettingGroupInfo, PluginSettingInfo } from '@/entities/settings'

/** What this installation is configured as, as the window already holds it. */
export interface Installation {
  readonly shortcuts?: ShortcutSettings | undefined
  readonly settings: InstallationSettings
  readonly plugin: InstallationPlugin
  readonly connections: InstallationConnections
  readonly identity: InstallationIdentity
  readonly licenses: InstallationLicenses
  readonly vectorRecipes: VectorRecipesApi
}

/** The plugins of the installation, what they declare and what the window does for them. */
export interface InstallationPlugin extends PluginFieldsHost {
  readonly processes: ProcessHost
  readonly plugins: Readonly<Ref<readonly PluginInfo[]>>
  readonly app: Readonly<Ref<readonly PluginSettingInfo[]>>
  readonly appGroups: Readonly<Ref<readonly PluginSettingGroupInfo[]>>
  readonly catalog: Readonly<Ref<readonly CatalogEntry[]>>
  readonly health: InstallationHealth
  /** A plugin whose last start failed, started once more. */
  retryPlugin(pluginId: string): void
  /** The views of the enabled plugins that belong to the page "Identity and licenses", in the order of the plugins. */
  getIdentityViews(): readonly IdentityView[]
  /** The slots a plugin draws, with what is placed in each; absent where the window offers none. */
  getSlotGroups?(pluginId: string): readonly SlotGroup[]
  /** The place of a slot another plugin draws, in words, such as "File Tree › Row menu"; empty for a slot of the window. */
  getSlotPlace?(slot: string): string
  readonly getAudits: (pluginId: string) => Promise<AuditAnswer>
  readonly getReport: (pluginId: string) => Promise<ReportAnswer>
  readonly files: InstallationPluginFiles
}

/** The health items of the plugins, the commands their fixes run, and which plugins are on. */
interface InstallationHealth {
  readonly items: Readonly<Ref<readonly PluginHealthItem[]>>
  readonly canRunCommand: (command: string) => boolean
  readonly isPluginEnabled: (pluginId: string) => boolean
  readonly runCommand: (command: string, values: Readonly<Record<string, string>>) => void
}

/** What a plugin keeps and serves as files. */
interface InstallationPluginFiles {
  /** How many files the folder of a plugin holds in the shown vault, `.numen/<plugin id>/`. */
  getPluginData(pluginId: string): Promise<number>
  /**
   * That folder deleted, with the text versions the plugin made there. The answer is why it was not
   * deleted, and empty where it was.
   */
  deletePluginData(pluginId: string): Promise<string>
  /** The README.md the plugin serves, and an empty text where it has none. */
  getReadme(pluginId: string): Promise<string>
}

/** The identity of this device, the key file that guards it and the devices linked to it. */
export interface InstallationIdentity extends IdentityCalls {
  readonly keyFile: KeyFileStore
  readonly devices: DeviceCalls
  readonly account: AccountPlugin
}

/** What the settings tab holds. */
export interface SettingsTabState {
  readonly installation: Installation
  readonly initialPluginId: Ref<string | null>
  readonly initialSearchQuery: Ref<string>
  readonly markedSetting: Ref<MarkedSetting | null>
}
