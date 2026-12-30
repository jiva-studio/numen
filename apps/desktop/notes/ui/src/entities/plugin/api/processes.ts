/**
 * The plugins that run, as the frontends of the plugins watch them.
 */
import { watch } from 'vue'
import {
  createStreamReader,
  createProcessClient,
  type LeaseHolder,
  type PluginProcessList,
} from '@numen/core-client'
import { getPluginText, type ProcessHost } from '@numen/plugin-host'
import { getLanguage, runInBackground } from '@numen/ui'
import type { WindowClients } from '@/shared/api/clients'

const translateHolder = (pluginId: string, { requester, reason, params }: LeaseHolder) => ({
  requester: getPluginText(pluginId, requester, params),
  reason: getPluginText(pluginId, reason, params),
})

/**
 * The plugins that run, over `pluginProcessService`: each watch follows the stream of the core, taken up
 * again after it drops, until the watch is disposed. The last list is sent again when the language changes.
 */
export const createProcessHost = (
  pluginProcessService: WindowClients['pluginProcessService'],
): ProcessHost => {
  const processClient = createProcessClient(pluginProcessService)
  return {
    watch: (handler) => {
      const listening = new AbortController()
      let latest: PluginProcessList | undefined
      const sendLatest = () => {
        if (!latest) return
        handler(
          latest.processes.map((one) => ({
            ...one,
            healthText: getPluginText(one.pluginId, one.healthText, one.params),
            details: one.details.map(({ label, value }) => ({
              label: getPluginText(one.pluginId, label, {}),
              value,
            })),
            startedBy: translateHolder(one.pluginId, one.startedBy),
            holders: one.holders.map((holder) => translateHolder(one.pluginId, holder)),
          })),
          latest.time,
        )
      }
      const stopLanguageWatch = watch(getLanguage, sendLatest)
      const follower = createStreamReader({
        isOpen: () => !listening.signal.aborted,
        setLost: () => undefined,
      })
      // A follower catches every fault of the stream it reads, so nothing reaches the error
      // handler.
      runInBackground(
        follower(
          () => processClient.watchProcesses(listening.signal),
          (list) => {
            latest = list
            sendLatest()
          },
        ),
        () => undefined,
      )
      return {
        dispose: () => {
          stopLanguageWatch()
          listening.abort()
        },
      }
    },
  }
}
