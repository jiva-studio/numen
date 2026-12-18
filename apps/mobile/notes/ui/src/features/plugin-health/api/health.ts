/** The health items of the plugins, read through the plugin health service of the core. */
import { createHealthClient } from '@numen/core-client'
import type { MobileClients } from '@/shared/api/clients'
import type { HealthLine } from '../lib/line'

/** The health items of every plugin over `pluginHealth`. */
export const createPluginHealthApi = (pluginHealth: MobileClients['pluginHealth']) => {
  const health = createHealthClient(pluginHealth)
  return {
    /** The items of every plugin as lines until the signal aborts: at once and again on every change. */
    watchHealthLines: async function* (signal: AbortSignal): AsyncGenerator<readonly HealthLine[]> {
      for await (const items of health.watchHealth(signal)) {
        yield items.map((item) => ({ id: `${item.pluginId}/${item.key}`, text: item.text }))
      }
    },
  }
}

export type PluginHealthApi = ReturnType<typeof createPluginHealthApi>
