/**
 * The purchases of the phone, one for the whole application: the store, and what the plugin Numen Account asks its
 * server about a purchase.
 */
import { computed, shallowRef, type Ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import type { StoreName, SubscriptionApi } from '@/entities/subscription'
import type { UsageApi } from '@/entities/usage'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'
import { getOrCreateIdentity } from './identity'
import type { PurchaseReference, StoreApi, StoreFailure, StorePurchase } from './store'

/** Why the server did not give the subscription of a paid purchase to the identity. */
type StorePurchaseError = 'alreadySubscribed' | 'otherIdentity' | 'ended' | 'unknownPurchase'

type ReportResult = Result<StorePurchaseError | undefined, string>

/** Why the server did not move the subscription of a purchase to the identity. */
type StoreRestoreError = Exclude<StorePurchaseError, 'otherIdentity'>

type RestoreResult = Result<StoreRestoreError | undefined, string>

/** `isUnconfirmed` is true while a paid purchase has no answer of the account server, or the server does not know it yet. */
export interface StorePurchases {
  readonly store: StoreApi
  readonly isUnconfirmed: Readonly<Ref<boolean>>
  readonly plans: {
    /** Creates the identity of the phone if it has none, when the person confirms a purchase. */
    getOrCreateIdentity(): Promise<Result<undefined, string>>
    /** Chooses the account server and returns the id to give to the store with a purchase of the plan. */
    prepare(planId: string): Promise<Result<string, string>>
    /** Reports a purchase whose plan changes later, finishes it in the store and reads the subscription; calls no listener. */
    reportChange(purchase: PurchaseReference): Promise<void>
  }
  /**
   * Reports a paid purchase, finishes it in the store unless the server does not know it yet, and, when the server gave
   * it to an identity, reads the subscription and the usage again. A purchase whose report waits for its answer is not
   * reported again: the caller gets that answer.
   */
  report(purchase: PurchaseReference): Promise<ReportResult>
  /**
   * Returns the purchases the store lists. An acknowledged one whose report still runs is returned after the subscription
   * was read again.
   */
  getPurchases(): Promise<Result<readonly StorePurchase[], StoreFailure>>
  /**
   * Reports each purchase the store lists as not acknowledged, and returns the listed ones but those the server says are
   * over. Asks the account server nothing when the store lists none.
   */
  reportUnfinished(): Promise<Result<readonly StorePurchase[], StoreFailure>>
  /**
   * Moves the subscription of a purchase to the identity of the phone, also from another identity, and then finishes the
   * purchase in the store and reads the subscription and the usage again. A purchase that did not move is left to its
   * report. Only the person asks for it.
   */
  restore(purchase: PurchaseReference): Promise<RestoreResult>
  /**
   * Calls `listener` each time the server confirmed a new purchase and gave the subscription again; a restore does not
   * call it. Returns the stop.
   */
  watchConfirmed(listener: () => void): () => void
}

export interface StorePurchaseDeps {
  readonly plugins: PluginCaller
  readonly service: string
  readonly store: StoreApi
  readonly subscription: SubscriptionApi
  readonly usage: UsageApi
}

/** A purchase as the account server takes it. */
interface ServedPurchase {
  readonly store: StoreName
  readonly purchaseToken: string
}

async function sendPrepare(
  plugins: PluginCaller,
  service: string,
  order: { readonly plan: string; readonly store: StoreName },
): Promise<Result<string, string>> {
  const answer = await plugins.call<object, { purchaserId: string }>(
    service,
    'PrepareStorePurchase',
    order,
  )
  return answer.ok
    ? asValue(answer.value.purchaserId)
    : asFailure(getFailureText(service, answer.error))
}

const callReport = (plugins: PluginCaller, service: string, purchase: ServedPurchase) =>
  plugins.call<object, { error?: StorePurchaseError }>(service, 'ReportStorePurchase', purchase)

async function sendRestore(
  plugins: PluginCaller,
  service: string,
  purchase: ServedPurchase,
): Promise<RestoreResult> {
  const answer = await plugins.call<object, { error?: StoreRestoreError }>(
    service,
    'RestoreStorePurchase',
    purchase,
  )
  return answer.ok ? asValue(answer.value.error) : asFailure(getFailureText(service, answer.error))
}

async function getSettledPurchases(
  store: StoreApi,
  reports: ReadonlyMap<string, Promise<ReportResult>>,
): Promise<Result<readonly StorePurchase[], StoreFailure>> {
  const listed = await store.getPurchases()
  if (!listed.ok) return listed
  const acknowledged = listed.value.filter((one) => one.isAcknowledged)
  await Promise.all(acknowledged.flatMap((one) => reports.get(one.purchaseId) ?? []))
  return listed
}

async function reportOpenPurchases(
  listed: readonly StorePurchase[],
  report: StorePurchases['report'],
): Promise<readonly StorePurchase[]> {
  const ended = new Set<string>()
  await Promise.all(
    listed.map(async (purchase) => {
      if (purchase.isAcknowledged) return
      const answer = await report(purchase)
      if (answer.ok && answer.value === 'ended') ended.add(purchase.purchaseId)
    }),
  )
  return listed.filter((one) => !ended.has(one.purchaseId))
}

function createUnconfirmedIds() {
  const unconfirmed = shallowRef<ReadonlySet<string>>(new Set())

  function setUnconfirmed(purchaseId: string, isWaiting: boolean): void {
    const ids = new Set(unconfirmed.value)
    if (isWaiting) ids.add(purchaseId)
    else ids.delete(purchaseId)
    unconfirmed.value = ids
  }

  return { unconfirmed, setUnconfirmed }
}

function createListeners() {
  const listeners = new Set<() => void>()
  return {
    notify: (): void => {
      for (const listener of listeners) listener()
    },
    watch: (listener: () => void): (() => void) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
  }
}

export function createStorePurchases({
  plugins,
  service,
  store,
  subscription,
  usage,
}: StorePurchaseDeps): StorePurchases {
  const { unconfirmed, setUnconfirmed } = createUnconfirmedIds()
  const running = new Map<string, Promise<ReportResult>>()
  const confirmations = createListeners()

  async function readAgain(): Promise<void> {
    await Promise.all([subscription.read(), usage.getUsage()])
  }

  async function finishConfirmed(): Promise<void> {
    await readAgain()
    if (subscription.isConfirmed.value) confirmations.notify()
  }

  async function sendReport({
    purchaseId,
    purchaseToken,
  }: PurchaseReference): Promise<ReportResult> {
    const answer = await callReport(plugins, service, { store: store.name, purchaseToken })
    const isFinal = answer.ok && answer.value.error !== 'unknownPurchase'
    setUnconfirmed(purchaseId, !isFinal)
    if (!answer.ok) return asFailure(getFailureText(service, answer.error))
    if (isFinal) await store.finishPurchase(purchaseId)
    if (answer.value.error === undefined) await finishConfirmed()
    return asValue(answer.value.error)
  }

  function report(purchase: PurchaseReference): Promise<ReportResult> {
    const { purchaseId } = purchase
    const known = running.get(purchaseId)
    if (known) return known
    const sent = sendReport(purchase).finally(() => running.delete(purchaseId))
    running.set(purchaseId, sent)
    return sent
  }

  async function reportChange({ purchaseId, purchaseToken }: PurchaseReference): Promise<void> {
    const answer = await callReport(plugins, service, { store: store.name, purchaseToken })
    if (answer.ok && answer.value.error !== 'unknownPurchase') await store.finishPurchase(purchaseId)
    await readAgain()
  }

  async function restore({ purchaseId, purchaseToken }: PurchaseReference): Promise<RestoreResult> {
    const restored = await sendRestore(plugins, service, { store: store.name, purchaseToken })
    if (!restored.ok || restored.value !== undefined) return restored
    setUnconfirmed(purchaseId, false)
    await store.finishPurchase(purchaseId)
    await readAgain()
    return restored
  }

  /** Forgets, of the ones `known` before the store was asked, the purchases it no longer lists, and those the server confirmed in an answer that was lost. */
  async function forgetSettled(
    known: ReadonlySet<string>,
    listed: readonly StorePurchase[],
  ): Promise<void> {
    const open = listed.filter((one) => !one.isAcknowledged).map((one) => one.purchaseId)
    const settled = [...known].filter((id) => !open.includes(id))
    for (const id of settled) setUnconfirmed(id, false)
    if (listed.some((one) => settled.includes(one.purchaseId))) await finishConfirmed()
  }

  return {
    store,
    isUnconfirmed: computed(() => unconfirmed.value.size > 0),
    plans: {
      getOrCreateIdentity: () => getOrCreateIdentity(plugins, service),
      prepare: (planId) => sendPrepare(plugins, service, { plan: planId, store: store.name }),
      reportChange,
    },
    report,
    getPurchases: () => getSettledPurchases(store, running),
    async reportUnfinished() {
      const known = unconfirmed.value
      const listed = await store.getPurchases()
      if (!listed.ok) return listed
      await forgetSettled(known, listed.value)
      return asValue(await reportOpenPurchases(listed.value, report))
    },
    restore,
    watchConfirmed: confirmations.watch,
  }
}
