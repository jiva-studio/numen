/**
 * The subscription of the identity with the choice of the account server, and the plans, which the plugin Numen Account
 * asks its server for, with their products in the store of the phone. The last ones read are kept on the phone for the
 * identity they belong to.
 */
import { computed, shallowRef, type Ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createAccountRecordStore, type AccountRecordDevice } from '@/shared/model/accountRecord'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'
import {
  readChoice,
  readPlans,
  readSubscription,
  type ServedPlan,
  type ServedSubscription,
  type StoreName,
  type Subscription,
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
 * the phone has none. `current` is the last known subscription, null when there is none, as on a phone without an
 * identity, and undefined while it is not known whether there is one; `isConfirmed` is whether the last read brought it.
 */
export interface SubscriptionApi {
  readonly known: Readonly<Ref<SubscriptionRecord | undefined>>
  readonly current: Readonly<Ref<Subscription | null | undefined>>
  readonly isConfirmed: Readonly<Ref<boolean>>
  readonly hasNoIdentity: Readonly<Ref<boolean>>
  /** The plans available to this phone, including the public list before it has an identity. */
  readonly plans: Readonly<Ref<readonly SubscriptionPlan[]>>
  /**
   * Reads the subscription and the plans of the identity of the phone into `known` and returns why a part could not be
   * read, empty when all of it was. A part that could not be read keeps its last value, and an answer for an identity
   * the phone no longer has is dropped. Without an identity only the public plans are read and kept in memory.
   */
  read(): Promise<string>
  /**
   * Reads the subscription alone into `known`, as `read` does. The account server is not asked while the person did
   * not choose it on this phone: `read` chooses it with the plans, this does not.
   */
  refresh(): Promise<string>
  /** Hides `known` at once, and shows it again only if it belongs to the identity the phone has now. */
  reloadForIdentity(): void
}

/** What one read brought; a part that was not read is undefined, and `problem` says why. */
interface ServerRead {
  readonly read: SubscriptionRead | undefined
  readonly plans: readonly SubscriptionPlan[] | undefined
  readonly problem: string
}

function createSubscriptionReader(plugins: PluginCaller, service: string, storeName: StoreName) {
  async function call<Res>(method: string): Promise<Result<Res, string>> {
    const answer = await plugins.call<object, Res>(service, method, {})
    return answer.ok ? asValue(answer.value) : asFailure(getFailureText(service, answer.error))
  }

  async function listPlans(): Promise<ServerRead> {
    const listed = await call<{ plans?: readonly ServedPlan[] }>('ListPlans')
    return {
      read: undefined,
      plans: listed.ok ? readPlans(listed.value.plans ?? [], storeName) : undefined,
      problem: listed.ok ? '' : listed.error,
    }
  }

  async function readServer(): Promise<ServerRead> {
    const [first, listed] = await Promise.all([
      call<ServedSubscription>('GetSubscription'),
      listPlans(),
    ])
    // Numen Account asks its server for no subscription until ListPlans has chosen the server on this phone.
    const isAskedEarly = first.ok && !readChoice(first.value).isChosen
    const served = isAskedEarly ? await call<ServedSubscription>('GetSubscription') : first
    const errors = [served.ok ? '' : served.error, listed.problem].filter(Boolean)
    const isAnswered =
      served.ok && (listed.plans !== undefined || readChoice(served.value).isChosen)
    return {
      read: isAnswered
        ? { subscription: readSubscription(served.value), choice: readChoice(served.value) }
        : undefined,
      plans: listed.plans,
      problem: [...new Set(errors)].join(' '),
    }
  }

  async function readChosenServer(): Promise<ServerRead> {
    const served = await call<ServedSubscription>('GetSubscription')
    if (!served.ok) return { read: undefined, plans: undefined, problem: served.error }
    const choice = readChoice(served.value)
    const read = choice.isChosen
      ? { subscription: readSubscription(served.value), choice }
      : undefined
    return { read, plans: undefined, problem: '' }
  }

  return { listPlans, readServer, readChosenServer }
}

export function createSubscriptionApi(
  plugins: PluginCaller,
  service: string,
  device: AccountRecordDevice & { readonly storeName: StoreName },
): SubscriptionApi {
  const store = createAccountRecordStore<SubscriptionRecord>(device, {
    key: 'numen.subscription',
    isRecord: isSubscriptionRecord,
  })
  let lastRevision = 0
  let appliedRevision = 0
  const isConfirmed = shallowRef(false)
  const publicPlans = shallowRef<readonly SubscriptionPlan[]>([])
  let loading: Promise<void> = Promise.resolve()

  function load(): void {
    isConfirmed.value = false
    publicPlans.value = []
    appliedRevision = ++lastRevision
    loading = store.load()
    runInBackground(loading, reportFailure)
  }

  const { listPlans, readServer, readChosenServer } = createSubscriptionReader(
    plugins,
    service,
    device.storeName,
  )

  function keepAnswer(account: string | undefined, answer: ServerRead): void {
    if (account === undefined) publicPlans.value = answer.plans ?? []
    else store.save(updateRecord(account, store.record.value, answer.read, answer.plans))
  }

  async function update(
    readParts: () => Promise<ServerRead>,
    readPublic?: () => Promise<ServerRead>,
  ): Promise<string> {
    lastRevision += 1
    const revision = lastRevision
    const before = await store.readAccount()
    if (!before.ok) return before.error
    const read = before.value === undefined ? readPublic : readParts
    if (!read) return ''
    const answer = await read()
    // A load that failed was reported where it ran.
    await loading.catch(() => undefined)
    const after = await store.readAccount()
    if (!after.ok) return after.error
    if (after.value !== before.value || revision < appliedRevision) return ''
    isConfirmed.value = answer.read !== undefined
    if (answer.read || answer.plans) {
      appliedRevision = revision
      keepAnswer(before.value, answer)
    }
    return answer.problem
  }

  load()
  return {
    known: store.record,
    current: computed(() => (store.hasNoIdentity.value ? null : store.record.value?.subscription)),
    isConfirmed,
    hasNoIdentity: store.hasNoIdentity,
    plans: computed(
      () => store.record.value?.plans ?? (store.hasNoIdentity.value ? publicPlans.value : []),
    ),
    read: () => update(readServer, listPlans),
    refresh: () => update(readChosenServer),
    reloadForIdentity: load,
  }
}
