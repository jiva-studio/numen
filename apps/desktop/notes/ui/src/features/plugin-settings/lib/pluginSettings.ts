import { SETTING_TYPE, type PluginInfo, type PluginSettingInfo } from '@/entities/settings'
import { IDENTITY_PAGE } from './settingsViews'
import { DEFAULT_TAB, getViewTab } from './settingsTabs'

/** Whether the setting is a list of text, drawn as a card of its own instead of a row. */
export function isListSetting(setting: PluginSettingInfo): boolean {
  return setting.type === SETTING_TYPE.list
}

/** Whether the setting is drawn as a row of a card of rows. */
export function isRowSetting(setting: PluginSettingInfo): boolean {
  return (
    setting.type !== SETTING_TYPE.connections &&
    setting.type !== SETTING_TYPE.slots &&
    setting.type !== SETTING_TYPE.launchRules &&
    setting.type !== SETTING_TYPE.keybindings &&
    !isListSetting(setting)
  )
}

/** Whether any of the settings is drawn as a row. */
export function hasRowSettings(settings: readonly PluginSettingInfo[]): boolean {
  return settings.some(isRowSetting)
}

/** Whether the plugin declares anything the Settings tab draws: settings it shows or views of its own that name no tab. */
export function hasPluginSettings(plugin: PluginInfo): boolean {
  const shown = plugin.settings.filter((one) => one.isShown !== false)
  return (
    hasRowSettings(shown) ||
    shown.some(isListSetting) ||
    (plugin.settingsViews ?? []).some(
      (one) => one.page !== IDENTITY_PAGE && getViewTab(one) === DEFAULT_TAB,
    )
  )
}
