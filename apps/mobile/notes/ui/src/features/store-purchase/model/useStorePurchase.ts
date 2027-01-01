import { onScopeDispose, ref, watch, type Ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { StoreName, SubscriptionApi } from '@/entities/subscription'
import { t } from '@/shared/lib/t'
import type { PurchaseReference, PurchaseRequest, StorePurchase } from '../api/store'
import type { StorePurchases } from '../api/storePurchases'
import type { OfferedPlan } from '../lib/offeredPlans'
import { getPlanStart, getRunningPlan } from '../lib/planChange'
import { createPurchaseRestore } from './createPurchaseRestore'
import { findReplacedPurchase, type ReplacedPurchase } from './findReplacedPurchase'
import type { PurchaseNotice } from './purchaseNotice'
import { usePlanOffers } from './usePlanOffers'

/** `getAccount` returns the fingerprint of the identity of the phone now, undefined without one. */
export interface StorePurchaseApis {
  readonly purchases: StorePurchases
  readonly subscription: SubscriptionApi
  readonly timer: Timer
  readonly getAccount: () => string | undefined
  readonly reloadIdentity: () => Promise<void>
}

/**
 * `storeName` is the store of the phone. `offers` are the plans it sells, undefined until they were read once. `notice` is why no plan can be bought now,
 * `isPaidForOtherIdentity` is true while the store account pays for a subscription this identity does not have, and
 * `restore.notice` is why the last restore moved nothing.
 */
export interface StorePurchaseState {
  readonly storeName: StoreName
  readonly offers: Readonly<Ref<readonly OfferedPlan[] | undefined>>
  readonly notice: Readonly<Ref<PurchaseNotice | undefined>>
  readonly isPaidForOtherIdentity: Readonly<Ref<boolean>>
  readonly isBusy: Readonly<Ref<boolean>>
  /** Buys the plan, in place of the running one when the identity has one it can change. */
  start(plan: OfferedPlan): Promise<void>
  /** Reads the offers and the purchases of the store account, and asks the account server only about an unconfirmed one. */
  loadOffers(): Promise<void>
  readonly restore: {
    readonly notice: Readonly<Ref<PurchaseNotice | undefined>>
    /**
     * Moves a subscription the store account pays for to the identity of the phone: the purchases are tried from the
     * newest, past those that ended or that the store does not know. Does nothing while a purchase or another restore
     * runs.
     */
    start(): Promise<void>
    closeNotice(): void
  }
}

/** A plan to buy, the plan it was chosen in place of, if any, and the identity it was chosen for. */
interface PlanOrder {
  readonly plan: OfferedPlan
  readonly currentId: string | undefined
  readonly account: string | undefined
}

async function getPurchaseAccount(
  { purchases, reloadIdentity, getAccount }: StorePurchaseApis,
  problem: Ref<PurchaseNotice | undefined>,
): Promise<string | undefined> {
  const created = await purchases.plans.getOrCreateIdentity()
  if (!created.ok) {
    problem.value = { reason: 'serverFailed', message: created.error }
    return undefined
  }
  await reloadIdentity()
  const account = getAccount()
  if (!account) problem.value = { reason: 'serverFailed', message: t('identity.notCreated') }
  return account
}

function createPurchaseSteps(
  apis: StorePurchaseApis,
  {
    problem,
    hasOtherPurchase,
    refreshPurchases,
  }: Pick<ReturnType<typeof usePlanOffers>, 'problem' | 'hasOtherPurchase' | 'refreshPurchases'>,
  isDropped: (order: PlanOrder) => boolean,
) {
  const { purchases, subscription } = apis

  function hasSubscription(): boolean {
    const known = subscription.known.value?.subscription
    return known !== undefined && known !== null && known.state !== 'expired'
  }

  async function readPurchases(): Promise<readonly StorePurchase[] | undefined> {
    const held = await purchases.reportUnfinished()
    if (!held.ok) problem.value = held.error
    return held.ok && !purchases.isUnconfirmed.value ? held.value : undefined
  }

  async function reportPaid(purchase: PurchaseReference): Promise<void> {
    const reported = await purchases.report(purchase)
    if (reported.ok && reported.value === undefined) return
    await subscription.read()
    if (reported.ok && reported.value === 'otherIdentity') hasOtherPurchase.value = true
  }

  async function reportBought(
    purchase: PurchaseReference,
    replaced: ReplacedPurchase | undefined,
  ): Promise<void> {
    if (!replaced || getPlanStart(purchases.store.name, replaced.change) !== 'atPeriodEnd') {
      await reportPaid(purchase)
      return
    }
    await purchases.plans.reportChange(purchase)
    await refreshPurchases()
  }

  async function purchasePlan(order: PlanOrder, replaced?: ReplacedPurchase): Promise<void> {
    const { id, storeProduct } = order.plan
    if (storeProduct === null || isDropped(order)) return
    const prepared = await purchases.plans.prepare(id)
    if (!prepared.ok) {
      await subscription.read()
      if (replaced || !hasSubscription()) {
        problem.value = { reason: 'serverFailed', message: prepared.error }
      }
      return
    }
    if (isDropped(order)) return
    const offer = { ...storeProduct, purchaserId: prepared.value }
    await openStore(replaced ? { ...offer, replaced } : offer)
  }

  async function openStore(request: PurchaseRequest): Promise<void> {
    const bought = await purchases.store.purchase(request)
    if (!bought.ok) problem.value = bought.error
    else if (bought.value.result === 'pending') problem.value = { reason: 'pending' }
    else if (bought.value.result === 'purchased') await reportBought(bought.value.purchase, request.replaced)
  }

  async function purchaseOrder(order: PlanOrder): Promise<void> {
    const listed = await readPurchases()
    if (!listed || isDropped(order)) return
    const { plan, currentId } = order
    if (currentId !== undefined) {
      const change = { plan, currentId, listed }
      const replaced = await findReplacedPurchase(change, subscription, purchases.store.name)
      if (!replaced.ok) problem.value = replaced.error
      else if (replaced.value) await purchasePlan(order, replaced.value)
    } else if (listed.length === 0) {
      const account = order.account ?? (await getPurchaseAccount(apis, problem))
      if (account) await purchasePlan({ ...order, account })
    } else {
      await subscription.read()
      hasOtherPurchase.value = true
    }
  }

  return { purchaseOrder }
}

/**
 * A purchase in the store, kept with the settings screen. It is dropped before the dialog of the store opens when the scope
 * that called this ends or the phone has another identity.
 */
export function useStorePurchase(apis: StorePurchaseApis): StorePurchaseState {
  const isBusy = ref(false)
  const planOffers = usePlanOffers(apis, isBusy)
  const { offers, notice, isPaidForOtherIdentity, problem, loadOffers } = planOffers
  const restoreNotice = ref<PurchaseNotice>()
  const restorePurchases = createPurchaseRestore(apis.purchases, apis.subscription, restoreNotice)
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
    await purchaseSteps.purchaseOrder(order)
  }

  const createOrder = (plan: OfferedPlan): PlanOrder => ({
    plan,
    currentId: getRunningPlan(apis.subscription.known.value, apis.purchases.store.name)?.id,
    account: apis.getAccount(),
  })

  async function restore(): Promise<void> {
    const account = apis.getAccount()
    clearNotices()
    await restorePurchases(() => isDropped({ account }))
  }

  watch(apis.getAccount, (_account, previous) => {
    clearNotices()
    if (previous !== undefined) planOffers.clearOffers()
  })
  onScopeDispose(() => {
    isClosed = true
  })

  return {
    storeName: apis.purchases.store.name,
    offers,
    notice,
    isPaidForOtherIdentity,
    isBusy,
    start: (plan) => run(() => startOrder(createOrder(plan))),
    loadOffers,
    restore: {
      notice: restoreNotice,
      start: () => run(restore),
      closeNotice: () => {
        restoreNotice.value = undefined
      },
    },
  }
}
