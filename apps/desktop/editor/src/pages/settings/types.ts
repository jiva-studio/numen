/**
 * The settings tab, and its contents.
 *
 * It holds nothing of its own: the window already keeps every setting it can
 * write, and this is a second way to the same values. A row here and the
 * command of the same name in the palette go through one piece of code.
 */
import type { Ref } from 'vue'
import type { ProcessHost } from '@numen/plugin-loader'
import type { CatalogEntry, PluginHealthItem } from '@/entities/plugin'
import type { InstallationConnections } from '@/features/connection-settings'
import type {
  IdentityView,
  InstallationSettings,
  MarkedSetting,
  PluginFieldsHost,
  SlotGroup,
} from '@/features/plugin-settings'
import type { IdentityInfo, KitProof } from '@/entities/identity'
import type { KeyFileStore } from '@/entities/key-file'
import type { DeviceCalls } from '@/features/identity-link'
import type { LicenseInfo } from '@/entities/license'
import type { PluginInfo, PluginSettingGroupInfo, PluginSettingInfo } from '@/entities/settings'
import type { Result } from '@numen/result'

/** What this installation is configured as, as the window already holds it. */
export interface Installation {
  readonly settings: InstallationSettings
  readonly plugin: InstallationPlugin
  readonly connections: InstallationConnections
  readonly identity: InstallationIdentity
  readonly licenses: InstallationLicenses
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
  readonly files: InstallationPluginFiles
}

/** The health items of the plugins, and the commands their fixes run. */
interface InstallationHealth {
  readonly items: Readonly<Ref<readonly PluginHealthItem[]>>
  readonly canRunCommand: (command: string) => boolean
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

/**
 * The identity of this device. The recovery words and the sheets of a kit pass through the calls that
 * take them and are not held here; the sheets of a new kit stay in the core.
 */
export interface InstallationIdentity {
  readonly keyFile: KeyFileStore
  readonly identity: Readonly<Ref<IdentityInfo | undefined>>
  readonly devices: DeviceCalls
  load(): Promise<void>
  create(words: readonly string[]): Promise<Result<IdentityInfo, string>>
  delete(): Promise<Result<void, string>>
  readonly recovery: {
    generateWords(): Promise<Result<readonly string[], string>>
    restore(proof: KitProof, signal?: AbortSignal): Promise<Result<IdentityInfo, string>>
    saveKit(proof: KitProof): Promise<Result<boolean, string>>
  }
}

/**
 * The licenses declared by the installed plugins, and their activation state on this machine.
 */
export interface InstallationLicenses {
  readonly list: Readonly<Ref<readonly LicenseInfo[]>>
  load(): Promise<void>
  watch(signal: AbortSignal): Promise<void>
  activate(licenseId: string, key: string): Promise<Result<LicenseInfo, string>>
  deactivate(licenseId: string): Promise<Result<LicenseInfo, string>>
}

/** What the settings tab holds. */
export interface SettingsTabState {
  readonly installation: Installation
  readonly initialPluginId: Ref<string | null>
  readonly initialSearchQuery: Ref<string>
  readonly markedSetting: Ref<MarkedSetting | null>
}
