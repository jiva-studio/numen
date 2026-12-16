/**
 * The plugin a settings page shows with its code audits, which are read when the page opens and
 * again whenever it shows another plugin. None are held while they are read, and an answer for
 * another plugin is dropped. A read the core cannot answer marks the audits unavailable, apart from
 * a plugin that has none. The plugin is undefined where the page has none to show.
 */
import { computed, shallowRef, watch, type ComputedRef } from 'vue'
import { createRequestGuard, runInBackground } from '@numen/ui'
import type { ManagedPlugin, PluginAudit } from '@numen/plugin-manager'
import type { InstallationPlugin } from '../types'

export interface PluginAuditsDeps {
  readonly getPluginId: () => string
  readonly getPlugin: () => ManagedPlugin | undefined
  readonly getManager: () => Pick<InstallationPlugin, 'getAudits'>
}

export function usePluginAudits(deps: PluginAuditsDeps): ComputedRef<ManagedPlugin | undefined> {
  const audits = shallowRef<readonly PluginAudit[]>([])
  const isUnavailable = shallowRef(false)
  const auditRequests = createRequestGuard()

  async function readAudits(pluginId: string): Promise<void> {
    const request = auditRequests.acquireRequest()
    const answer = await deps.getManager().getAudits(pluginId)
    if (!request.isCurrent) return
    audits.value = answer.ok ? answer.value : []
    isUnavailable.value = !answer.ok
  }

  watch(
    deps.getPluginId,
    (pluginId) => {
      audits.value = []
      isUnavailable.value = false
      runInBackground(readAudits(pluginId), () => undefined)
    },
    { immediate: true },
  )

  return computed(() => {
    const plugin = deps.getPlugin()
    return plugin && { ...plugin, audits: audits.value, isAuditUnavailable: isUnavailable.value }
  })
}
