/** The health items of the plugins, read through the plugin health service of the core. */
import { computed, shallowRef } from 'vue'
import { createHealthWatchClient, type PluginHealthItem, type Transport } from '@numen/core-client'
import { getPluginText } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import { createHealthClients } from '@/shared/api/clients'
import { waitToFollowAgain } from '@/shared/api/followAgain'
import type { HealthLine } from '../lib/line'

/** The health items of every plugin over the transport of the core. */
export const createPluginHealthApi = (transport: Transport) => {
  const health = createHealthWatchClient(createHealthClients(transport))
  const report = shallowRef<{ items: readonly PluginHealthItem[]; cleared: readonly string[] }>({
    items: [],
    cleared: [],
  })
  const known = computed(() =>
    report.value.items.map((item): HealthLine => ({
      id: `${item.pluginId}/${item.key}`,
      key: item.key,
      text: getPluginText(item.pluginId, item.text, item.params),
      severity: item.severity,
    })),
  )
  let followers = 0
  let following = new AbortController()

  async function follow(signal: AbortSignal): Promise<void> {
    const isStopped = (): boolean => signal.aborted
    while (!isStopped()) {
      try {
        for await (const next of health.watchReports(signal)) report.value = next
      } catch {
        if (isStopped()) return
      }
      await waitToFollowAgain()
    }
  }

  return {
    /** The items the core sent last, kept while they are not followed. */
    known,
    cleared: computed(() => report.value.cleared),
    /**
     * Keeps `known` up to date until the function returned is called. All followers share one stream, which is opened
     * again after a pause when the core ends it or it fails.
     */
    followHealthLines: (): (() => void) => {
      followers += 1
      if (followers === 1) {
        following = new AbortController()
        runInBackground(follow(following.signal), reportFailure)
      }
      return () => {
        followers -= 1
        if (followers === 0) following.abort()
      }
    },
    /** The text of the item a plugin reports under a key, as the core holds it now, or undefined when there is none. */
    readHealthText: async (pluginId: string, key: string): Promise<string | undefined> => {
      const stop = new AbortController()
      try {
        for await (const next of health.watchHealth(stop.signal)) {
          const item = next.find((one) => one.pluginId === pluginId && one.key === key)
          return item && getPluginText(pluginId, item.text, item.params)
        }
        return undefined
      } finally {
        stop.abort()
      }
    },
  }
}

export type PluginHealthApi = ReturnType<typeof createPluginHealthApi>
