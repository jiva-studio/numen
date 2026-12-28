/** The plugins of the settings with the texts of their manifests in the language of the window. */
import type { ShallowRef } from 'vue'
import {
  MANIFEST_DESCRIPTION_KEY,
  MANIFEST_NAME_KEY,
  getCommandTitleKey,
  getConnectionTypeKey,
  getEditorExtensionTitleKey,
  getHandlerTitleKey,
  getManifestText,
  getOperationTitleKey,
  getSettingGroupTitleKey,
  getSettingKey,
  getSettingOptionKey,
  getSettingsTabTitleKey,
  getSettingsViewTitleKey,
  getTabKindTitleKey,
  getTextKindTitleKey,
} from '@numen/plugin-host'
import type {
  PluginContribution,
  PluginContributionKind,
  PluginInfo,
  PluginSettingGroupInfo,
  PluginSettingInfo,
  PluginSettingOption,
} from '../lib/configuration'

type GetText = (key: string, english: string) => string

const ITEM_KEYS: Readonly<Partial<Record<PluginContributionKind, (id: string) => string>>> = {
  commands: getCommandTitleKey,
  tabKinds: getTabKindTitleKey,
  handlers: getHandlerTitleKey,
  textKinds: getTextKindTitleKey,
  connectionTypes: (id) => getConnectionTypeKey(id, 'title'),
  operations: getOperationTitleKey,
  editorExtensions: getEditorExtensionTitleKey,
}

const translateContribution = (one: PluginContribution, getText: GetText): PluginContribution => {
  const getKey = ITEM_KEYS[one.kind]
  if (!getKey) return one
  return {
    ...one,
    items: one.items.map((item) => ({ ...item, text: getText(getKey(item.detail), item.text) })),
  }
}

const translateSetting = (one: PluginSettingInfo, getText: GetText): PluginSettingInfo => {
  const translateOptions = (options: readonly PluginSettingOption[]) =>
    options.map((option) => ({
      ...option,
      title: getText(getSettingOptionKey(one.key, option.value, 'title'), option.title),
      detail: getText(getSettingOptionKey(one.key, option.value, 'detail'), option.detail),
    }))
  return {
    ...one,
    title: getText(getSettingKey(one.key, 'title'), one.title),
    description: getText(getSettingKey(one.key, 'description'), one.description),
    ...(one.details && { details: getText(getSettingKey(one.key, 'details'), one.details) }),
    ...(one.options && { options: translateOptions(one.options) }),
    ...(one.activeOptions && { activeOptions: translateOptions(one.activeOptions) }),
  }
}

const translateTitles = <T extends { readonly id: string; readonly title: string }>(
  items: readonly T[],
  getKey: (id: string) => string,
  getText: GetText,
): readonly T[] => items.map((one) => ({ ...one, title: getText(getKey(one.id), one.title) }))

function translatePlugin(plugin: PluginInfo): PluginInfo {
  const { settingsViews, settingsTabs, settingGroups, contributions } = plugin
  const getText: GetText = (key, english) => getManifestText(plugin.id, key, english)
  return {
    ...plugin,
    name: getText(MANIFEST_NAME_KEY, plugin.name),
    description: getText(MANIFEST_DESCRIPTION_KEY, plugin.description),
    settings: plugin.settings.map((one) => translateSetting(one, getText)),
    ...(settingsViews && {
      settingsViews: translateTitles(settingsViews, getSettingsViewTitleKey, getText),
    }),
    ...(settingsTabs && {
      settingsTabs: translateTitles(settingsTabs, getSettingsTabTitleKey, getText),
    }),
    ...(settingGroups && {
      settingGroups: translateTitles(settingGroups, getSettingGroupTitleKey, getText),
    }),
    ...(contributions && {
      contributions: contributions.map((one) => translateContribution(one, getText)),
    }),
  }
}

const getCoreText: GetText = (key, english) => getManifestText('', key, english)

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
    translateTitles(declared.value, getSettingGroupTitleKey, getCoreText),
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
