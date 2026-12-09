import type { Component, Ref } from 'vue'
import type { PluginSettingInfo, SettingEdit } from '@/entities/settings'
import type { JsonValue } from '@/shared/api/json'

/** The component a plugin registered for a view of its settings page. */
export interface ViewComponent {
  readonly component: Component
}

/** A view a plugin registered for the page "Identity and licenses", and the plugin it belongs to. */
export interface IdentityView extends ViewComponent {
  readonly pluginId: string
  readonly pluginName: string
  readonly id: string
}

/**
 * The settings of the installation, read and written in place. `getPlatform` answers the operating
 * system of the window: darwin, windows or linux; the `app.platform` of conditions.
 */
export interface InstallationSettings {
  getSetting(at: readonly string[]): JsonValue | undefined
  /** A setting as the vault last answered it, never a value asked for and not yet answered. */
  getConfirmedSetting(at: readonly string[]): JsonValue | undefined
  /** Whether the write of a setting is in flight. */
  isPending(at: readonly string[]): boolean
  /**
   * Whether the value requested at a path is not yet in the declaration the window holds: from the
   * request until the read that carries it is taken.
   */
  isRequested(at: readonly string[]): boolean
  getPlatform(): string
  write(content: readonly SettingEdit[]): void
  readonly app: Readonly<Ref<readonly PluginSettingInfo[]>>
  readonly file: Readonly<Ref<string>>
}

/** One entry a slot holds, named by the key a stored layout refers to it by. */
export interface SlotContributor {
  readonly group?: string | undefined
  readonly key: string
  readonly label: string
  readonly pluginName: string
}

/** A slot a plugin draws and its entries, in the order the slot draws them when nothing is stored. */
export interface SlotGroup {
  readonly slot: string
  readonly title: string
  readonly contributors: readonly SlotContributor[]
}

/**
 * What the fields of one plugin ask of the plugins of the installation. `getSettingsViews` answers the
 * components a plugin's frontend registered for its settings views, by view id; a view the plugin
 * declares and has not registered is absent.
 */
export interface PluginFieldsHost {
  /**
   * Opens the machine's native picker for a plugin's setting of type file or folder, and
   * writes the chosen path. Resolves to an empty string where the path was written or none
   * was chosen.
   */
  choosePath(pluginId: string, key: string): Promise<string>
  getSettingsViews(pluginId: string): ReadonlyMap<string, ViewComponent>
}

/** A setting of one plugin the settings tab was opened at. Each request is a new object. */
export interface MarkedSetting {
  readonly pluginId: string
  readonly setting: string
}
