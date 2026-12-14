/**
 * The plugin a settings page shows with what the public registry publishes of it: its code audits
 * and its report, each read as `usePluginAudits` and `usePluginReport` read them.
 */
import type { ComputedRef } from 'vue'
import type { ManagedPlugin } from '@numen/plugin-manager'
import type { InstallationPlugin } from '../types'
import { usePluginAudits } from './usePluginAudits'
import { usePluginReport } from './usePluginReport'

export interface PluginRegistryDeps {
  readonly getPluginId: () => string
  readonly getPlugin: () => ManagedPlugin | undefined
  readonly getManager: () => Pick<InstallationPlugin, 'getAudits' | 'getReport'>
}

export function usePluginRegistry(
  deps: PluginRegistryDeps,
): ComputedRef<ManagedPlugin | undefined> {
  const audited = usePluginAudits(deps)
  return usePluginReport({ ...deps, getPlugin: () => audited.value })
}
