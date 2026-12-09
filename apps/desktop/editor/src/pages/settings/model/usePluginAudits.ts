/**
 * The code audits of the plugin a settings page shows, read when the page opens and again whenever
 * it shows another plugin. None are held while they are read, and an answer for another plugin is
 * dropped.
 */
import { shallowRef, watch, type Ref } from 'vue'
import { createRequestGuard, runInBackground } from '@numen/ui'
import type { PluginAudit } from '@numen/plugin-manager'
import type { InstallationPlugin } from '../types'

export function usePluginAudits(
  getPluginId: () => string,
  getAudits: InstallationPlugin['getAudits'],
): Readonly<Ref<readonly PluginAudit[]>> {
  const audits = shallowRef<readonly PluginAudit[]>([])
  const reads = createRequestGuard()

  async function readAudits(pluginId: string): Promise<void> {
    const request = reads.acquireRequest()
    const list = await getAudits(pluginId)
    if (request.isCurrent) audits.value = list
  }

  watch(
    getPluginId,
    (pluginId) => {
      audits.value = []
      runInBackground(readAudits(pluginId), () => undefined)
    },
    { immediate: true },
  )

  return audits
}
