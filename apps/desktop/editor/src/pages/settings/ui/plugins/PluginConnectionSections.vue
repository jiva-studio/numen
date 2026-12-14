<script setup lang="ts">
/**
 * The settings of a plugin that hold connection rows, each as a card of its own under the card of
 * the other settings: a row with the title and what the setting is for, then the rows of connections. A setting
 * whose condition fails is not shown. The choice to discover is kept in the plugin field `discover`, by
 * the key of each setting; a setting that declares discover discovers until it is turned off. A setting of
 * the shell that is not set shows the detected connections the core uses for it.
 */
import { listDetectedRows, writeRows, type StoredRow } from '@/entities/connection'
import { SETTING_TYPE, type PluginInfo, type PluginSettingInfo } from '@/entities/settings'
import type { JsonObject, JsonValue } from '@/shared/api/json'
import {
  useEnumFields,
  usePendingPluginSettings,
  usePluginFields,
  type InstallationSettings,
  type PluginFieldsHost,
} from '@/features/plugin-settings'
import { ConnectionRows, type InstallationConnections } from '@/features/connection-settings'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  settings: InstallationSettings
  host: PluginFieldsHost
  connections: InstallationConnections
  plugin: PluginInfo
}>()

const emit = defineEmits<{
  (e: 'open-connections'): void
}>()

/* --------------------------------- State ---------------------------------- */
const DISCOVER_FIELD = 'discover'
const APP_OWNER = 'app'
const deps = {
  getSettings: () => props.settings,
  getHost: () => props.host,
  getPlugin: () => props.plugin,
}
const { getValue, setSetting } = usePluginFields(deps)
const { isPending } = usePendingPluginSettings(deps)
const { getShownSettings } = useEnumFields(deps)

/* -------------------------------- Handlers -------------------------------- */
function onRowsChange(key: string, rows: readonly StoredRow[]): void {
  setSetting(key, writeRows(rows))
}

function onDiscover(key: string, isOn: boolean): void {
  setSetting(DISCOVER_FIELD, { ...getDiscoverChoices(), [key]: isOn })
}

/* -------------------------------- Helpers --------------------------------- */
function getDiscoverChoices(): JsonObject {
  const choices = getValue(DISCOVER_FIELD)
  return isJsonObject(choices) ? choices : {}
}

function isJsonObject(value: JsonValue | undefined): value is JsonObject {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function getRowsValue(setting: PluginSettingInfo): JsonValue | undefined {
  const value = getValue(setting.key)
  if (value !== undefined || props.plugin.id !== APP_OWNER) return value
  const rows = listDetectedRows(
    props.connections.list.value,
    props.connections.types.value,
    setting.operations ?? [],
  )
  return rows.length > 0 ? writeRows(rows) : undefined
}

function isDiscovering(setting: PluginSettingInfo): boolean {
  if (setting.discover !== true) return false
  const choice = getDiscoverChoices()[setting.key]
  return typeof choice === 'boolean' ? choice : true
}
</script>

<template>
  <template v-for="setting in getShownSettings()" :key="setting.key">
    <ConnectionRows
      v-if="setting.type === SETTING_TYPE.connections"
      :setting="setting"
      :value="getRowsValue(setting)"
      :connections="props.connections"
      :is-discovering="isDiscovering(setting)"
      :is-pending="isPending(setting.key)"
      @change="(rows) => onRowsChange(setting.key, rows)"
      @discover="(isOn) => onDiscover(setting.key, isOn)"
      @open-connections="emit('open-connections')"
    />
  </template>
</template>
