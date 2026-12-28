/**
 * The plugins that run, as the frontends of the plugins watch them.
 */
import {
  MANIFEST_NAME_KEY,
  createStreamReader,
  createProcessClient,
  type LeaseHolder,
} from '@numen/core-client'
import { getManifestText, getPluginText, type ProcessHost } from '@numen/plugin-host'
import { runInBackground } from '@numen/ui'
import type { WindowClients } from '@/shared/api/clients'

const translateHolder = (pluginId: string, { requester, reason, params }: LeaseHolder) => ({
  requester: getPluginText(pluginId, requester, params),
  reason: getPluginText(pluginId, reason, params),
})

/**
 * The plugins that run, over `pluginProcessService`: each watch follows the stream of the core, taken up
 * again after it drops, until the watch is disposed.
 */
export const createProcessHost = (
  pluginProcessService: WindowClients['pluginProcessService'],
): ProcessHost => {
  const processClient = createProcessClient(pluginProcessService)
  return {
    watch: (handler) => {
      const listening = new AbortController()
      const follower = createStreamReader({
        isOpen: () => !listening.signal.aborted,
        setLost: () => undefined,
      })
      // A follower catches every fault of the stream it reads, so nothing reaches the error
      // handler.
      runInBackground(
        follower(
          () => processClient.watchProcesses(listening.signal),
          (list) =>
            handler(
              list.processes.map((one) => ({
                ...one,
                pluginName: getManifestText(one.pluginId, MANIFEST_NAME_KEY, one.pluginName),
                healthText: getPluginText(one.pluginId, one.healthText, one.params),
                startedBy: translateHolder(one.pluginId, one.startedBy),
                holders: one.holders.map((holder) => translateHolder(one.pluginId, holder)),
              })),
              list.time,
            ),
        ),
        () => undefined,
      )
      return { dispose: () => listening.abort() }
    },
  }
}
