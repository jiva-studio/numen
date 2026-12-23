/** The read of the used part of the monthly allowance, which the plugin Numen Compute asks its server for. */
import type { Ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { PluginCaller } from '@/shared/api/pluginService'
import { hasResetDay, type Usage } from '../lib/usage'
import { createUsageStore, type UsageDevice } from './usageStore'

/**
 * The usage of the allowance, one for every place that shows it. `usage` is the last one read for the identity of the
 * phone, also by an earlier start of the app; undefined while none is known.
 */
export interface UsageApi {
  readonly usage: Readonly<Ref<Usage | undefined>>
  /**
   * Reads the usage of the identity of the phone; fails without an identity, and creates none. A usage that was read
   * replaces `usage`, unless a later read began or the identity changed meanwhile; a failed read leaves it.
   */
  getUsage(): Promise<Result<Usage, string>>
  /** Hides `usage` at once and shows it again only if it belongs to the identity the phone has now; asks no server. */
  reloadForIdentity(): void
}

export function createUsageApi(
  plugins: PluginCaller,
  service: string,
  device: UsageDevice,
): UsageApi {
  const store = createUsageStore(device)
  let revision = 0
  runInBackground(store.load(), reportFailure)

  async function callGetUsage(): Promise<Result<Usage, string>> {
    const answer = await plugins.call<Record<string, never>, Usage>(service, 'GetUsage', {})
    if (!answer.ok) return asFailure(answer.error.message)
    return hasResetDay(answer.value)
      ? asValue(answer.value)
      : asFailure('The answer holds no usage.')
  }

  return {
    usage: store.usage,
    getUsage: async () => {
      revision += 1
      const own = revision
      store.hideExpiredUsage()
      const account = await store.readAccount()
      const answer = await callGetUsage()
      const currentAccount = await store.readAccount()
      if (own === revision && answer.ok && account !== undefined && account === currentAccount) {
        store.save(account, answer.value)
      }
      return answer
    },
    reloadForIdentity: () => {
      revision += 1
      runInBackground(store.load(), reportFailure)
    },
  }
}
