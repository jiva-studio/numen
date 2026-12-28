/**
 * The purchases of the phone, one for the whole application: Google Play, and what the plugin Numen Account asks its
 * server about a purchase.
 */
import { computed, shallowRef, type Ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import type { SubscriptionApi } from '@/entities/subscription'
import type { UsageApi } from '@/entities/usage'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'
import type { PlayBillingApi, PlayBillingFailure, StorePurchase } from './playBilling'

/** Why the server did not give the subscription of a paid purchase to the identity. */
type StorePurchaseError = 'alreadySubscribed' | 'otherIdentity' | 'ended' | 'unknownPurchase'

type ReportResult = Result<StorePurchaseError | undefined, string>

/** Why the server did not move the subscription of a purchase to the identity. */
type StoreRestoreError = Exclude<StorePurchaseError, 'otherIdentity'>

type RestoreResult = Result<StoreRestoreError | undefined, string>

/** `isUnconfirmed` is true while a paid purchase has no answer of the account server, or the server does not know it yet. */
export interface StorePurchases {
  readonly play: PlayBillingApi
  readonly isUnconfirmed: Readonly<Ref<boolean>>
  /** Chooses the account server and returns the id to give to Google with a purchase of the plan. */
  prepare(planId: string): Promise<Result<string, string>>
  /**
   * Reports a paid purchase and, when the server gave it to an identity, reads the subscription and the usage again. A
   * token whose report waits for its answer is not reported again: the caller gets that answer.
   */
  report(purchaseToken: string): Promise<ReportResult>
  /**
   * Returns the purchases Google lists. An acknowledged one whose report still runs is returned after the subscription
   * was read again.
   */
  getPurchases(): Promise<Result<readonly StorePurchase[], PlayBillingFailure>>
  /**
   * Reports each purchase Google lists as not acknowledged, and returns the listed ones but those the server says are
   * over. Asks the account server nothing when Google lists none.
   */
  reportUnfinished(): Promise<Result<readonly StorePurchase[], PlayBillingFailure>>
  /**
   * Moves the subscription of a purchase to the identity of the phone, also from another identity, and then reads the
   * subscription and the usage again. Only the person asks for it.
   */
  restore(purchaseToken: string): Promise<RestoreResult>
  /**
   * Calls `listener` each time the server confirmed a new purchase and gave the subscription again; a restore does not
   * call it. Returns the stop.
   */
  watchConfirmed(listener: () => void): () => void
}

export interface StorePurchaseDeps {
  readonly plugins: PluginCaller
  readonly service: string
  readonly play: PlayBillingApi
  readonly subscription: SubscriptionApi
  readonly usage: UsageApi
}

const STORE = 'googlePlay'

async function sendPrepare(
  plugins: PluginCaller,
  service: string,
  planId: string,
): Promise<Result<string, string>> {
  const answer = await plugins.call<object, { purchaserId: string }>(
    service,
    'PrepareStorePurchase',
    { plan: planId, store: STORE },
  )
  return answer.ok
    ? asValue(answer.value.purchaserId)
    : asFailure(getFailureText(service, answer.error))
}

async function sendRestore(
  plugins: PluginCaller,
  service: string,
  purchaseToken: string,
): Promise<RestoreResult> {
  const answer = await plugins.call<object, { error?: StoreRestoreError }>(
    service,
    'RestoreStorePurchase',
    { store: STORE, purchaseToken },
  )
  return answer.ok ? asValue(answer.value.error) : asFailure(getFailureText(service, answer.error))
}

async function getSettledPurchases(
  play: PlayBillingApi,
  reports: ReadonlyMap<string, Promise<ReportResult>>,
): Promise<Result<readonly StorePurchase[], PlayBillingFailure>> {
  const listed = await play.getPurchases()
  if (!listed.ok) return listed
  const acknowledged = listed.value.filter((one) => one.isAcknowledged)
  await Promise.all(acknowledged.flatMap((one) => reports.get(one.purchaseToken) ?? []))
  return listed
}

function createUnconfirmedTokens() {
  const unconfirmed = shallowRef<ReadonlySet<string>>(new Set())

  function setUnconfirmed(purchaseToken: string, isWaiting: boolean): void {
    const tokens = new Set(unconfirmed.value)
    if (isWaiting) tokens.add(purchaseToken)
    else tokens.delete(purchaseToken)
    unconfirmed.value = tokens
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
  play,
  subscription,
  usage,
}: StorePurchaseDeps): StorePurchases {
  const { unconfirmed, setUnconfirmed } = createUnconfirmedTokens()
  const running = new Map<string, Promise<ReportResult>>()
  const confirmations = createListeners()

  async function readAgain(): Promise<void> {
    await Promise.all([subscription.read(), usage.getUsage()])
  }

  async function finishConfirmed(): Promise<void> {
    await readAgain()
    if (subscription.isConfirmed.value) confirmations.notify()
  }

  async function sendReport(purchaseToken: string): Promise<ReportResult> {
    const answer = await plugins.call<object, { error?: StorePurchaseError }>(
      service,
      'ReportStorePurchase',
      { store: STORE, purchaseToken },
    )
    setUnconfirmed(purchaseToken, !answer.ok || answer.value.error === 'unknownPurchase')
    if (!answer.ok) return asFailure(getFailureText(service, answer.error))
    if (answer.value.error === undefined) await finishConfirmed()
    return asValue(answer.value.error)
  }

  function report(purchaseToken: string): Promise<ReportResult> {
    const known = running.get(purchaseToken)
    if (known) return known
    const sent = sendReport(purchaseToken).finally(() => running.delete(purchaseToken))
    running.set(purchaseToken, sent)
    return sent
  }

  async function restore(purchaseToken: string): Promise<RestoreResult> {
    const restored = await sendRestore(plugins, service, purchaseToken)
    if (!restored.ok || restored.value !== undefined) return restored
    setUnconfirmed(purchaseToken, false)
    await readAgain()
    return restored
  }

  /** Forgets, of the ones `known` before Google was asked, the purchases Google no longer lists, and those the server confirmed in an answer that was lost. */
  async function forgetSettled(
    known: ReadonlySet<string>,
    listed: readonly StorePurchase[],
  ): Promise<void> {
    const open = listed.filter((one) => !one.isAcknowledged).map((one) => one.purchaseToken)
    const settled = [...known].filter((token) => !open.includes(token))
    for (const token of settled) setUnconfirmed(token, false)
    if (listed.some((one) => settled.includes(one.purchaseToken))) await finishConfirmed()
  }

  return {
    play,
    isUnconfirmed: computed(() => unconfirmed.value.size > 0),
    prepare: (planId) => sendPrepare(plugins, service, planId),
    report,
    getPurchases: () => getSettledPurchases(play, running),
    async reportUnfinished() {
      const known = unconfirmed.value
      const listed = await play.getPurchases()
      if (!listed.ok) return listed
      await forgetSettled(known, listed.value)
      const ended = new Set<string>()
      await Promise.all(
        listed.value.map(async ({ purchaseToken, isAcknowledged }) => {
          if (isAcknowledged) return
          const answer = await report(purchaseToken)
          if (answer.ok && answer.value === 'ended') ended.add(purchaseToken)
        }),
      )
      return asValue(listed.value.filter((one) => !ended.has(one.purchaseToken)))
    },
    restore,
    watchConfirmed: confirmations.watch,
  }
}
