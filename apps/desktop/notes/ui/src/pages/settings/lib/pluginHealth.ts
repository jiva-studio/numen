/**
 * The health items of the plugins as the plugin manager draws them, and the settings their fixes
 * name.
 */
import { getPluginText } from '@numen/plugin-host'
import type { PluginHealth } from '@numen/plugin-manager'
import {
  isHealthActionOffered,
  type HealthActionGate,
  type PluginHealthItem,
} from '@/entities/plugin'
import { WORDS as words } from '../words'

/** The items of one plugin as the manager draws them; a fix the window does not offer has no button. */
export function getManagedHealth(
  items: readonly PluginHealthItem[],
  pluginId: string,
  gate: HealthActionGate,
): readonly PluginHealth[] {
  return items
    .filter((item) => item.pluginId === pluginId)
    .map((item) => ({
      key: item.key,
      severity: item.severity,
      text: getPluginText(pluginId, item.text, item.params),
      detail: getPluginText(pluginId, item.detail, item.params),
      actionLabel: isHealthActionOffered(item.action, gate)
        ? getPluginText(pluginId, item.action.title, item.params) || words.healthAction
        : '',
    }))
}

/** The items of every plugin as the manager draws them, by the id of the plugin. */
export function groupManagedHealth(
  items: readonly PluginHealthItem[],
  gate: HealthActionGate,
): Readonly<Record<string, readonly PluginHealth[]>> {
  const ids = [...new Set(items.map((item) => item.pluginId))]
  return Object.fromEntries(ids.map((id) => [id, getManagedHealth(items, id, gate)]))
}

/** The keys of the settings the fixes of the items of the plugin name. */
export function getMarkedSettings(
  items: readonly PluginHealthItem[],
  pluginId: string,
): readonly string[] {
  return items
    .filter((item) => item.pluginId === pluginId)
    .map((item) => item.action?.values['setting'] ?? '')
    .filter((setting) => setting !== '')
}
