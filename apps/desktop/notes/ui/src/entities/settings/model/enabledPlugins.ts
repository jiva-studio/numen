/**
 * The plugins the core has enabled, as it last announced them. The settings file names a plugin enabled
 * before the core serves its files and lists its commands, so what loads a plugin reads it here and not
 * in the file.
 */
import { shallowRef } from 'vue'
import type { SettingEdit } from '../lib/configuration'

/** The field of a plugin's settings the host keeps: whether the plugin runs. */
export const HOST_FIELD_ENABLED = 'enabled'

const SWITCH_VALUES: Readonly<Record<string, boolean>> = { true: true, false: false }

/** The plugins the core lists, and whether the settings of the window have one enabled. */
export interface EnabledPluginsDeps {
  readonly listPlugins: () => readonly { readonly id: string }[]
  readonly isEnabledInSettings: (pluginId: string) => boolean
}

export function createEnabledPlugins(deps: EnabledPluginsDeps) {
  const announced = shallowRef<ReadonlyMap<string, boolean>>(new Map())

  const readSettings = (kept: ReadonlyMap<string, boolean>): ReadonlyMap<string, boolean> =>
    new Map(
      deps.listPlugins().map(({ id }) => [id, kept.get(id) ?? deps.isEnabledInSettings(id)]),
    )

  return {
    /** Takes the plugins listed for the first time as the settings name them; the others stay as announced. */
    takePlugins: (): void => {
      announced.value = readSettings(announced.value)
    },
    /**
     * Takes a batch of the stream of changes. An empty batch is the first after the stream was lost, and
     * the settings read since say what it may have announced.
     */
    takeBatch: (batch: readonly SettingEdit[]): void => {
      if (batch.length === 0) {
        announced.value = readSettings(new Map())
        return
      }
      const next = new Map(announced.value)
      for (const { at, value } of batch) {
        const [pluginId, key] = at
        if (pluginId === undefined || key !== HOST_FIELD_ENABLED || at.length !== 2) continue
        const isEnabled = SWITCH_VALUES[value]
        if (isEnabled === undefined) next.delete(pluginId)
        else next.set(pluginId, isEnabled)
      }
      announced.value = next
    },
    /** Whether the core has the plugin enabled; a plugin not listed yet is as the settings name it. */
    isPluginEnabled: (pluginId: string): boolean =>
      announced.value.get(pluginId) ?? deps.isEnabledInSettings(pluginId),
  }
}
