/** The read of the used part of the monthly allowance, which the plugin Numen Compute asks its server for. */
import { asFailure, asValue, type Result } from '@numen/result'
import type { PluginCaller } from '@/shared/api/pluginService'
import { hasResetDay, type Usage } from '../lib/usage'

export interface UsageApi {
  /** Reads the usage of the identity of the phone; fails without an identity, and creates none. */
  getUsage(): Promise<Result<Usage, string>>
}

export function createUsageApi(plugins: PluginCaller, service: string): UsageApi {
  return {
    getUsage: async () => {
      const answer = await plugins.call<Record<string, never>, Usage>(service, 'GetUsage', {})
      if (!answer.ok) return asFailure(answer.error.message)
      return hasResetDay(answer.value)
        ? asValue(answer.value)
        : asFailure('The answer holds no usage.')
    },
  }
}
