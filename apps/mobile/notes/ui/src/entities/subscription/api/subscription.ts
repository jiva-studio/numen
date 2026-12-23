/**
 * The subscription of the identity with the choice of the account server, and the plans, which the plugin Numen Account
 * asks its server for. The last ones read are kept on the phone for the identity they belong to.
 */
import type { Ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createAccountRecordStore, type AccountRecordDevice } from '@/shared/model/accountRecord'
import type { PluginCaller } from '@/shared/api/pluginService'
import {
  readChoice,
  readPlans,
  readSubscription,
  type ServedPlan,
  type ServedSubscription,
  type SubscriptionPlan,
  type SubscriptionRead,
} from '../lib/subscription'
import {
  isSubscriptionRecord,
  updateRecord,
  type SubscriptionRecord,
} from '../lib/subscriptionRecord'

/**
 * The subscription and the plans, one for every place that shows them. `known` is the last ones read for the identity of
 * the phone, also by an earlier start of the app. `hasNoIdentity` is whether the last answer about the identity was that
 * the phone has none.
 */
export interface SubscriptionApi {
  readonly known: Readonly<Ref<SubscriptionRecord | undefined>>
  readonly hasNoIdentity: Readonly<Ref<boolean>>
  /**
   * Reads the subscription and the plans of the identity of the phone into `known` and returns why a part could not be
   * read, empty when all of it was. A part that could not be read keeps its last value, and an answer for an identity
   * the phone no longer has is dropped. Reads nothing without an identity.
   */
  read(): Promise<string>
  /** Hides `known` at once, and shows it again only if it belongs to the identity the phone has now. */
  reloadForIdentity(): void
}

/** What one read brought; a part that was not read is undefined, and `problem` says why. */
interface ServerRead {
  readonly read: SubscriptionRead | undefined
  readonly plans: readonly SubscriptionPlan[] | undefined
  readonly problem: string
}

export function createSubscriptionApi(
  plugins: PluginCaller,
  service: string,
  device: AccountRecordDevice,
): SubscriptionApi {
  const store = createAccountRecordStore<SubscriptionRecord>(device, {
    key: 'numen.subscription',
    isRecord: isSubscriptionRecord,
  })
  let lastRevision = 0
  let appliedRevision = 0
  let loading: Promise<void> = Promise.resolve()

  function load(): void {
    loading = store.load()
    runInBackground(loading, reportFailure)
  }

  async function call<Res>(method: string): Promise<Result<Res, string>> {
    const answer = await plugins.call<object, Res>(service, method, {})
    return answer.ok ? asValue(answer.value) : asFailure(answer.error.message)
  }

  async function readServer(): Promise<ServerRead> {
    const [first, listed] = await Promise.all([
      call<ServedSubscription>('GetSubscription'),
      call<{ plans?: readonly ServedPlan[] }>('ListPlans'),
    ])
    // Numen Account asks its server for no subscription until ListPlans has chosen the server on this phone.
    const isAskedEarly = first.ok && !readChoice(first.value).isChosen
    const served = isAskedEarly ? await call<ServedSubscription>('GetSubscription') : first
    const errors = [served, listed].flatMap((one) => (one.ok ? [] : [one.error]))
    const isAnswered = served.ok && (listed.ok || readChoice(served.value).isChosen)
    return {
      read: isAnswered
        ? { subscription: readSubscription(served.value), choice: readChoice(served.value) }
        : undefined,
      plans: listed.ok ? readPlans(listed.value.plans ?? []) : undefined,
      problem: [...new Set(errors)].join(' '),
    }
  }

  async function read(): Promise<string> {
    lastRevision += 1
    const revision = lastRevision
    const before = await store.readAccount()
    if (!before.ok) return before.error
    if (before.value === undefined) return ''
    const answer = await readServer()
    // A load that failed was reported where it ran.
    await loading.catch(() => undefined)
    const after = await store.readAccount()
    if (!after.ok) return after.error
    if (after.value !== before.value || revision < appliedRevision) return ''
    if (answer.read || answer.plans) {
      appliedRevision = revision
      store.save(updateRecord(before.value, store.record.value, answer.read, answer.plans))
    }
    return answer.problem
  }

  load()
  return { known: store.record, hasNoIdentity: store.hasNoIdentity, read, reloadForIdentity: load }
}
