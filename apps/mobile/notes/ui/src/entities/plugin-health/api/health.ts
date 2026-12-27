/** The health items of the plugins, read through the plugin health service of the core. */
import { shallowRef } from 'vue'
import { createHealthWatchClient, type Transport } from '@numen/core-client'
import { reportFailure, runInBackground } from '@numen/ui'
import { createHealthClients } from '@/shared/api/clients'
import { waitToFollowAgain } from '@/shared/api/followAgain'
import type { HealthLine } from '../lib/line'

/** The health items of every plugin over the transport of the core. */
export const createPluginHealthApi = (transport: Transport) => {
  const health = createHealthWatchClient(createHealthClients(transport))
  const known = shallowRef<readonly HealthLine[]>([])
  let followers = 0
  let following = new AbortController()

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

  async function follow(signal: AbortSignal): Promise<void> {
    const isStopped = (): boolean => signal.aborted
    while (!isStopped()) {
      try {
        for await (const next of watchHealthLines(signal)) known.value = next
      } catch {
        if (isStopped()) return
      }
      await waitToFollowAgain()
    }
  }

  return {
    /** The items the core sent last, kept while they are not followed. */
    known,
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
        for await (const items of health.watchHealth(stop.signal)) {
          return items.find((item) => item.pluginId === pluginId && item.key === key)?.text
        }
        return undefined
      } finally {
        stop.abort()
      }
    },
  }
}

export type PluginHealthApi = ReturnType<typeof createPluginHealthApi>
