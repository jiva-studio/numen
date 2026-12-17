/**
 * The plugin a settings page shows with the report the public registry publishes of it, which is
 * read when the page opens and again whenever it shows another plugin. None is held while it is
 * read, and an answer for another plugin is dropped. A read the core cannot answer leaves the plugin
 * without a report. The plugin is undefined where the page has none to show.
 */
import { computed, shallowRef, watch, type ComputedRef } from 'vue'
import { createRequestGuard, runInBackground } from '@numen/ui'
import type { ManagedPlugin, PluginReport } from '@numen/plugin-manager'
import type { InstallationPlugin } from '../types'

export interface PluginReportDeps {
  readonly getPluginId: () => string
  readonly getPlugin: () => ManagedPlugin | undefined
  readonly getManager: () => Pick<InstallationPlugin, 'getReport'>
}

export function usePluginReport(deps: PluginReportDeps): ComputedRef<ManagedPlugin | undefined> {
  const report = shallowRef<PluginReport | null>(null)
  const reportRequests = createRequestGuard()

  async function readReport(pluginId: string): Promise<void> {
    const request = reportRequests.acquireRequest()
    const answer = await deps.getManager().getReport(pluginId)
    if (!request.isCurrent) return
    report.value = answer.ok ? answer.value : null
  }

  watch(
    deps.getPluginId,
    (pluginId) => {
      report.value = null
      runInBackground(readReport(pluginId), () => undefined)
    },
    { immediate: true },
  )

  return computed(() => {
    const plugin = deps.getPlugin()
    return plugin && { ...plugin, report: report.value }
  })
}
