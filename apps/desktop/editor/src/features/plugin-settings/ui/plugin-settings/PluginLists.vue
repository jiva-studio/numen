<script setup lang="ts">
/**
 * The list settings of a plugin, each a card of its own: the list items as rows, with Add in the
 * header of the card. Without a group they are the lists that name none; with one, the lists of that
 * group. A list whose condition fails is not shown, and keeps its value.
 */
import { ListGroup } from '../list-group'
import type { InstallationSettings, MarkedSetting, PluginFieldsHost } from '../../types'
import type { PluginInfo } from '@/entities/settings'
import {
  useEnumFields,
  usePluginFields,
  createPluginLists,
  useSettingDefaults,
} from '../../model/usePluginFields'
import { getSectionSettings, getSettingSections } from '../../lib/settingSections'
import { isListSetting } from '../../lib/pluginSettings'
import { WORDS as words } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  settings: InstallationSettings
  host: PluginFieldsHost
  plugin: PluginInfo
  marked?: readonly string[]
  focused?: MarkedSetting | null
  group?: string
}>()

/* --------------------------------- State ---------------------------------- */
const fieldDeps = {
  getSettings: () => props.settings,
  getHost: () => props.host,
  getPlugin: () => props.plugin,
}
const fields = usePluginFields(fieldDeps)
const { getShownSettings } = useEnumFields(fieldDeps)
const {
  getListSetting,
  addItem: onListAdd,
  removeItem: onListRemove,
} = createPluginLists(fieldDeps, fields)
const { isChanged, resetSetting: onReset } = useSettingDefaults(fieldDeps)

function getDrawnLists() {
  const sections = getSettingSections(getShownSettings(), props.plugin.settingGroups)
  return getSectionSettings(sections, props.group).filter(isListSetting)
}
</script>

<template>
  <ListGroup
    v-for="setting in getDrawnLists()"
    :key="setting.key"
    :at="`${props.plugin.id}-${setting.key}`"
    :name="setting.title"
    :detail="setting.description"
    :details="setting.details"
    :items="getListSetting(setting.key, setting.default)"
    :is-marked="props.marked?.includes(setting.key) ?? false"
    :focus="props.focused?.setting === setting.key ? props.focused : null"
    :is-changed="isChanged(setting)"
    :words="words"
    :data-testid="`setting-list-${setting.key}`"
    @add="(item) => onListAdd(setting, item)"
    @remove="(item) => onListRemove(setting, item)"
    @reset="onReset(setting)"
  />
</template>
