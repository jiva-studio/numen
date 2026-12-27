/**
 * The plugins the core has enabled, as it last announced them. The settings file names a plugin enabled
 * before the core serves its files and lists its commands, so what loads a plugin reads it here and not
 * in the file.
 */
import { shallowRef, type Ref } from 'vue'
import { createEmitter } from '@/shared/api/emitter'
import type { JsonValue } from '@/shared/api/json'
import type { SettingEdit } from '../lib/configuration'

/** The field of a plugin's settings the host keeps: whether the plugin runs. */
export const HOST_FIELD_ENABLED = 'enabled'

const SWITCH_VALUES: Readonly<Record<string, boolean>> = { true: true, false: false }

/**
 * Whether a batch of changes may switch a plugin on or off. An empty batch is the first after the stream was lost, and
 * may hold any change.
 */
export const hasPluginSwitch = (batch: readonly SettingEdit[]): boolean =>
  batch.length === 0 || batch.some(({ at }) => at.length === 2 && at[1] === HOST_FIELD_ENABLED)

export function createPluginSwitches(
  plugins: Readonly<Ref<readonly { readonly id: string }[]>>,
  getCommittedSetting: (path: readonly string[]) => JsonValue | undefined,
) {
  const changeEmitter = createEmitter<readonly SettingEdit[]>()
  const announced = shallowRef<ReadonlyMap<string, boolean>>(new Map())
  const announcementCounts = shallowRef<ReadonlyMap<string, number>>(new Map())

  const isEnabledInSettings = (pluginId: string): boolean =>
    getCommittedSetting([pluginId, HOST_FIELD_ENABLED]) !== false

  const readSettings = (kept: ReadonlyMap<string, boolean>): ReadonlyMap<string, boolean> =>
    new Map(plugins.value.map(({ id }) => [id, kept.get(id) ?? isEnabledInSettings(id)]))

  /**
   * Takes a batch of the stream of changes. An empty batch is the first after the stream was lost, and
   * the settings read since say what it may have announced.
   */
  const takeBatch = (batch: readonly SettingEdit[]): void => {
    if (batch.length === 0) {
      announced.value = readSettings(new Map())
      return
    }
    const next = new Map(announced.value)
    const counts = new Map(announcementCounts.value)
    for (const { at, value } of batch) {
      const [pluginId, key] = at
      if (pluginId === undefined || key !== HOST_FIELD_ENABLED || at.length !== 2) continue
      const isEnabled = SWITCH_VALUES[value]
      if (isEnabled === undefined) next.delete(pluginId)
      else next.set(pluginId, isEnabled)
      counts.set(pluginId, (counts.get(pluginId) ?? 0) + 1)
    }
    announced.value = next
    announcementCounts.value = counts
  }
  // The first subscriber, so every other one finds the plugins as the batch announces them.
  changeEmitter.subscribe(takeBatch)

  return {
    changes: changeEmitter,
    /** Takes the plugins listed for the first time as the settings name them; the others stay as announced. */
    takePlugins: (): void => {
      announced.value = readSettings(announced.value)
    },
    /** Whether the core has the plugin enabled; a plugin not listed yet is as the settings name it. */
    isPluginEnabled: (pluginId: string): boolean =>
      announced.value.get(pluginId) ?? isEnabledInSettings(pluginId),
    /**
     * How many times the core has announced the switch of the plugin. It grows also where the settings already
     * named the announced value, so a load that failed before the core served the plugin runs again.
     */
    getAnnouncementCount: (pluginId: string): number => announcementCounts.value.get(pluginId) ?? 0,
  }
}
