/** The fields of the settings of a plugin, the views it registers for them, and the slots it draws. */
export { default as PluginSettings } from './ui/plugin-settings/PluginSettings.vue'
export { default as SettingsViews } from './ui/plugin-settings/SettingsViews.vue'
export { default as PluginSlots } from './ui/plugin-slots/PluginSlots.vue'
export { ListField } from './ui/list-field'
export { useEnumFields, usePendingPluginSettings, usePluginFields } from './model/usePluginFields'
export { createPluginSettings } from './model/createPluginSettings'
export { hasPluginSettings } from './lib/pluginSettings'
export { getIdentityViews } from './lib/settingsViews'
export { getSlotRows } from './lib/slotLayout'
export { WORDS as PLUGIN_SETTINGS_WORDS } from './words'
export type {
  IdentityView,
  InstallationSettings,
  MarkedSetting,
  PluginFieldsHost,
  SlotContributor,
  SlotGroup,
  ViewComponent,
} from './types'
