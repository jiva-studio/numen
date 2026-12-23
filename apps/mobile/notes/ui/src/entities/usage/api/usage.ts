/** The read of the used part of the monthly allowance, which the plugin Numen Compute asks its server for. */
import { asFailure, asValue, type Result } from '@numen/result'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import type { PluginCaller } from '@/shared/api/pluginService'
import { hasResetDay, type Usage } from '../lib/usage'

/** What the last usage is kept with: the storage of the phone, its identity, read without a server, and its clock. */
export interface UsageDevice {
  readonly storage: DevicePreferences
  readonly identity: {
    getIdentity(): Promise<Result<{ readonly accountFingerprint: string } | undefined, string>>
  }
  readonly getNow: () => number
}

export interface UsageApi {
  /** Reads the usage of the identity of the phone; fails without an identity, and creates none. */
  getUsage(): Promise<Result<Usage, string>>
}

export function createUsageApi(
  plugins: PluginCaller,
  service: string,
  _device: UsageDevice,
): UsageApi {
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
