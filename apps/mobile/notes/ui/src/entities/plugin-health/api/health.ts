/** The health items of the plugins, read through the plugin health service of the core. */
import { shallowRef } from 'vue'
import { createHealthClient, createPluginHealthRpc, type Transport } from '@numen/core-client'
import type { HealthLine } from '../lib/line'

/** The health items of every plugin over the transport of the core. */
export const createPluginHealthApi = (transport: Transport) => {
  const health = createHealthClient(createPluginHealthRpc(transport))
  /** The items of every plugin as lines until the signal aborts: at once and again on every change. */
  async function* watchHealthLines(signal: AbortSignal): AsyncGenerator<readonly HealthLine[]> {
    for await (const items of health.watchHealth(signal)) {
      yield items.map((item) => ({
        id: `${item.pluginId}/${item.key}`,
        key: item.key,
        text: item.text,
        severity: item.severity,
      }))
    }
  }
  return {
    /** The items the last watch brought, kept for the next one. */
    known: shallowRef<readonly HealthLine[]>([]),
    watchHealthLines,
    /** The items of every plugin as lines, as the core holds them now. */
    readHealthLines: async (): Promise<readonly HealthLine[]> => {
      const stop = new AbortController()
      try {
        for await (const lines of watchHealthLines(stop.signal)) return lines
        return []
      } finally {
        stop.abort()
      }
    },
  }
}

export type PluginHealthApi = ReturnType<typeof createPluginHealthApi>
