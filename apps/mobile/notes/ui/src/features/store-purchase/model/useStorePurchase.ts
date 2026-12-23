import { onScopeDispose, ref, watch, type Ref } from 'vue'
import type { SubscriptionApi } from '@/entities/subscription'
import type { StorePurchases } from '../api/storePurchases'
import type { OfferedPlan } from '../lib/offeredPlans'
import { createPurchaseRestore } from './createPurchaseRestore'
import type { PurchaseNotice } from './purchaseNotice'
import { usePlanOffers } from './usePlanOffers'

/** `getAccount` returns the fingerprint of the identity of the phone now, undefined without one. */
export interface StorePurchaseApis {
  readonly purchases: StorePurchases
  readonly subscription: SubscriptionApi
  readonly getAccount: () => string | undefined
  readonly hasBackup: () => boolean
}

/**
 * `offers` are the plans Google sells, undefined until they were read once; `backup.isAsked` is true while a purchase
 * waits for the check of the recovery words. `notice` is why no plan can be bought now, `isPaidForOtherIdentity` is true
 * while the Google account pays for a subscription this identity does not have, and `restore.notice` is why the last
 * restore moved nothing.
 */
export interface StorePurchaseState {
  readonly offers: Readonly<Ref<readonly OfferedPlan[] | undefined>>
  readonly notice: Readonly<Ref<PurchaseNotice | undefined>>
  readonly isPaidForOtherIdentity: Readonly<Ref<boolean>>
  readonly isBusy: Readonly<Ref<boolean>>
  /** Buys the plan. An identity without a backup stops it at `backup.isAsked`. */
  start(plan: OfferedPlan): Promise<void>
  /** Reads the offers and the purchases of the Google account, and asks the account server only about an unconfirmed one. */
  loadOffers(): Promise<void>
  readonly restore: {
    readonly notice: Readonly<Ref<PurchaseNotice | undefined>>
    /**
     * Moves a subscription the Google account pays for to the identity of the phone: the purchases are tried from the
     * newest, past those that ended or that the store does not know. Does nothing while a purchase or another restore
     * runs.
     */
    start(): Promise<void>
    closeNotice(): void
  }
  readonly backup: {
    readonly isAsked: Ref<boolean>
    /** Goes on with the purchase after the check passed; does nothing when none waits. */
    resume(): Promise<void>
    /** Drops the purchase that waits. */
    drop(): void
  }
}

/** A plan to buy, and the identity it was chosen for. */
interface PlanOrder {
  readonly plan: OfferedPlan
  readonly account: string | undefined
}

function createPurchaseSteps(
  { purchases, subscription }: StorePurchaseApis,
  {
    problem,
    hasOtherPurchase,
  }: Pick<ReturnType<typeof usePlanOffers>, 'problem' | 'hasOtherPurchase'>,
  isDropped: (order: PlanOrder) => boolean,
) {
  function hasSubscription(): boolean {
    const known = subscription.known.value?.subscription
    return known !== undefined && known !== null && known.state !== 'expired'
  }

  /** Whether the Google account pays for nothing, so a purchase cannot be refused or paid twice. */
  async function checkAccount(): Promise<boolean> {
    const held = await purchases.reportUnfinished()
    if (!held.ok) {
      problem.value = { reason: held.error }
      return false
    }
    if (purchases.isUnconfirmed.value) return false
    if (held.value.length === 0) return true
    await subscription.read()
    hasOtherPurchase.value = true
    return false
  }

  async function reportPaid(purchaseToken: string): Promise<void> {
    const reported = await purchases.report(purchaseToken)
    if (reported.ok && reported.value === undefined) return
    await subscription.read()
    if (reported.ok && reported.value === 'otherIdentity') hasOtherPurchase.value = true
  }

  async function purchasePlan(order: PlanOrder): Promise<void> {
    const { id, googlePlay } = order.plan
    if (googlePlay === null || isDropped(order)) return
    const prepared = await purchases.prepare(id)
    if (!prepared.ok) {
      await subscription.read()
      if (!hasSubscription()) problem.value = { reason: 'serverFailed', message: prepared.error }
      return
    }
    if (isDropped(order)) return
    const bought = await purchases.play.purchase({ ...googlePlay, purchaserId: prepared.value })
    if (!bought.ok) problem.value = { reason: bought.error }
    else if (bought.value.result === 'purchased') await reportPaid(bought.value.purchaseToken)
  }

  return { checkAccount, purchasePlan }
}

/**
 * A purchase in the store, kept with the settings screen: the pages of the recovery words take the place of the plans.
 * It is dropped before the dialog of Google opens when the scope that called this ends or the phone has another identity.
 */
export function useStorePurchase(apis: StorePurchaseApis): StorePurchaseState {
  const isBusy = ref(false)
  const isAsked = ref(false)
  const planOffers = usePlanOffers(apis, isBusy)
  const { offers, notice, isPaidForOtherIdentity, problem, loadOffers } = planOffers
  const restoreNotice = ref<PurchaseNotice>()
  const restorePurchases = createPurchaseRestore(apis.purchases, apis.subscription, restoreNotice)
  let waiting: PlanOrder | undefined
  let isClosed = false

  const isDropped = (order: Pick<PlanOrder, 'account'>): boolean =>
    isClosed || order.account !== apis.getAccount()
  const purchaseSteps = createPurchaseSteps(apis, planOffers, isDropped)

  function clearNotices(): void {
    problem.value = undefined
    restoreNotice.value = undefined
  }

  async function run(work: () => Promise<void>): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    await work().finally(() => {
      isBusy.value = false
    })
  }

  async function startOrder(order: PlanOrder): Promise<void> {
    clearNotices()
    if (!(await purchaseSteps.checkAccount())) return
    if (apis.hasBackup()) return purchaseSteps.purchasePlan(order)
    waiting = order
    isAsked.value = true
  }

  async function restore(): Promise<void> {
    const account = apis.getAccount()
    clearNotices()
    await restorePurchases(() => isDropped({ account }))
  }

  function drop(): void {
    waiting = undefined
    isAsked.value = false
  }

  watch(apis.getAccount, (_account, previous) => {
    clearNotices()
    if (previous !== undefined) planOffers.clearOffers()
    drop()
  })
  onScopeDispose(() => {
    isClosed = true
  })

  return {
    offers,
    notice,
    isPaidForOtherIdentity,
    isBusy,
    start: (plan) => run(() => startOrder({ plan, account: apis.getAccount() })),
    loadOffers,
    restore: {
      notice: restoreNotice,
      start: () => run(restore),
      closeNotice: () => {
        restoreNotice.value = undefined
      },
    },
    backup: {
      isAsked,
      resume: async () => {
        const order = waiting
        drop()
        if (order) await run(() => purchaseSteps.purchasePlan(order))
      },
      drop,
    },
  }
}
