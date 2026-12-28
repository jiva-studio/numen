/** The plugins of the settings with the texts of their manifests in the language of the window. */
import type { ShallowRef } from 'vue'
import { getPluginText } from '@numen/plugin-host'
import type {
  PluginContribution,
  PluginInfo,
  PluginSettingGroupInfo,
  PluginSettingInfo,
  PluginSettingOption,
} from '../lib/configuration'

type GetText = (text: string) => string

const translateContribution = (one: PluginContribution, getText: GetText): PluginContribution => ({
  ...one,
  items: one.items.map((item) => ({
    ...item,
    text: getText(item.text),
    detail: one.kind === 'slots' ? getText(item.detail) : item.detail,
  })),
})

const translateSetting = (one: PluginSettingInfo, getText: GetText): PluginSettingInfo => {
  const isProvider = one.optionsFrom?.startsWith('providers:') ?? false
  const translateOptions = (options: readonly PluginSettingOption[]) =>
    options.map((option) => ({
      ...option,
      title: isProvider ? getPluginText(option.value, option.title, {}) : getText(option.title),
      detail: getText(option.detail),
    }))
  return {
    ...one,
    title: getText(one.title),
    description: getText(one.description),
    ...(one.details && { details: getText(one.details) }),
    ...(one.options && { options: translateOptions(one.options) }),
    ...(one.activeOptions && { activeOptions: translateOptions(one.activeOptions) }),
  }
}

const translateTitles = <T extends { readonly title: string }>(
  items: readonly T[],
  getText: GetText,
): readonly T[] => items.map((one) => ({ ...one, title: getText(one.title) }))

function translatePlugin(plugin: PluginInfo): PluginInfo {
  const { settingsViews, settingsTabs, settingGroups, contributions } = plugin
  const getText: GetText = (text) => getPluginText(plugin.id, text, {})
  return {
    ...plugin,
    description: getText(plugin.description),
    settings: plugin.settings.map((one) => translateSetting(one, getText)),
    ...(settingsViews && { settingsViews: translateTitles(settingsViews, getText) }),
    ...(settingsTabs && { settingsTabs: translateTitles(settingsTabs, getText) }),
    ...(settingGroups && { settingGroups: translateTitles(settingGroups, getText) }),
    ...(contributions && {
      contributions: contributions.map((one) => translateContribution(one, getText)),
    }),
  }
}

const getCoreText: GetText = (text) => getPluginText('', text, {})

/** Reads give the translated texts; a write replaces the settings as the core declares them. */
export const createAppAccessor = (declared: ShallowRef<readonly PluginSettingInfo[]>) => ({
  get: (): readonly PluginSettingInfo[] =>
    declared.value.map((one) => translateSetting(one, getCoreText)),
  set: (settings: readonly PluginSettingInfo[]): void => {
    declared.value = settings
  },
})

/** Reads give the translated titles; a write replaces the groups as the core declares them. */
export const createAppGroupsAccessor = (
  declared: ShallowRef<readonly PluginSettingGroupInfo[]>,
) => ({
  get: (): readonly PluginSettingGroupInfo[] =>
    translateTitles(declared.value, getCoreText),
  set: (groups: readonly PluginSettingGroupInfo[]): void => {
    declared.value = groups
  },
})

/** Reads give the translated texts; a write replaces the plugins as the core declares them. */
export const createPluginsAccessor = (declared: ShallowRef<readonly PluginInfo[]>) => ({
  get: (): readonly PluginInfo[] => declared.value.map(translatePlugin),
  set: (plugins: readonly PluginInfo[]): void => {
    declared.value = plugins
  },
})
