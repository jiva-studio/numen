/** The read of the used part of the monthly allowance, which the plugin Numen Compute asks its server for. */
import type { Ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'
import { isScreenShown } from '@/shared/api/screen'
import { t } from '@/shared/lib/t'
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
   * replaces `usage`, unless a later read began or the identity changed meanwhile; a failed read leaves it. While a
   * read of `refreshUsage` waits for its answer, returns that answer and starts no other.
   */
  getUsage(): Promise<Result<Usage, string>>
  /**
   * Reads the usage as `getUsage` does; reads nothing without an identity, while the app is hidden or while another
   * read waits for its answer.
   */
  refreshUsage(): Promise<void>
  /**
   * Hides `usage` at once, shows it again only if it belongs to the identity the phone has now, and reads a new one as
   * `refreshUsage` does.
   */
  reloadForIdentity(): void
}

const getAccount = (read: Result<string | undefined, string>): string | undefined =>
  read.ok ? read.value : undefined

interface PendingRead {
  readonly isRefresh: boolean
  readonly answer: Promise<Result<Usage, string>>
}

export function createUsageApi(
  plugins: PluginCaller,
  service: string,
  device: UsageDevice,
): UsageApi {
  const store = createUsageStore(device)
  let revision = 0
  let pending: PendingRead | undefined
  runInBackground(store.load(), reportFailure)

  async function callGetUsage(): Promise<Result<Usage, string>> {
    const answer = await plugins.call<Record<string, never>, Usage>(service, 'GetUsage', {})
    if (!answer.ok) return asFailure(getFailureText(service, answer.error))
    return hasResetDay(answer.value)
      ? asValue(answer.value)
      : asFailure(t('usage.missing'))
  }

  async function readUsage(knownAccount?: string): Promise<Result<Usage, string>> {
    revision += 1
    const own = revision
    const account = knownAccount ?? getAccount(await store.readAccount())
    const answer = await callGetUsage()
    const currentAccount = getAccount(await store.readAccount())
    if (own === revision && answer.ok && account !== undefined && account === currentAccount) {
      store.save(account, answer.value)
    }
    return answer
  }

  function startRead(knownAccount?: string): Promise<Result<Usage, string>> {
    const read: PendingRead = {
      isRefresh: knownAccount !== undefined,
      answer: readUsage(knownAccount).finally(() => {
        if (pending === read) pending = undefined
      }),
    }
    pending = read
    return read.answer
  }

  async function refreshUsage(): Promise<void> {
    store.hideExpiredUsage()
    if (pending !== undefined) return
    const own = revision
    const account = getAccount(await store.readAccount())
    if (account === undefined || own !== revision || !isScreenShown()) return
    await startRead(account)
  }

  return {
    usage: store.usage,
    getUsage: () => {
      store.hideExpiredUsage()
      return pending?.isRefresh === true ? pending.answer : startRead()
    },
    refreshUsage,
    reloadForIdentity: () => {
      revision += 1
      pending = undefined
      runInBackground(store.load(), reportFailure)
      runInBackground(refreshUsage(), reportFailure)
    },
  }
}
