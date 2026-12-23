import { computed, onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue'
import type { SubscriptionApi } from '@/entities/subscription'
import type { PlanOffer } from '@/shared/api/playBilling'
import type { StorePurchases } from '../api/storePurchases'
import { getOfferedPlans, type OfferedPlan } from '../lib/offeredPlans'
import { createPurchaseRestore } from './createPurchaseRestore'

/**
 * Why no plan can be bought now: the store sells nothing on this phone (`unavailable`), a paid purchase waits for the
 * account server (`unconfirmed`), or the Google account pays for another identity (`otherIdentity`), which leaves the
 * plans on the page.
 */
type PurchaseNotice = 'unavailable' | 'unconfirmed' | 'otherIdentity'

/** `getAccount` returns the fingerprint of the identity of the phone now, undefined without one. */
export interface StorePurchaseApis {
  readonly purchases: StorePurchases
  readonly subscription: SubscriptionApi
  readonly getAccount: () => string | undefined
  readonly hasBackup: () => boolean
}

/**
 * `offers` are the plans Google sells, undefined until they were read once; `backup.isAsked` is true while a purchase
 * waits for the check of the recovery words. `restoreProblem` is the text of the last restore that moved nothing.
 */
export interface StorePurchaseState {
  readonly offers: Readonly<Ref<readonly OfferedPlan[] | undefined>>
  readonly notice: Readonly<Ref<PurchaseNotice | undefined>>
  readonly isBusy: Readonly<Ref<boolean>>
  /** Buys the plan. An identity without a backup stops it at `backup.isAsked`. */
  start(plan: OfferedPlan): Promise<void>
  loadOffers(): Promise<void>
  /**
   * Moves a subscription the Google account pays for to the identity of the phone: the purchases are tried from the
   * newest, past those that ended or that the store does not know. Does nothing while a
   * purchase or another restore runs.
   */
  restore(): Promise<void>
  readonly restoreProblem: Readonly<Ref<string>>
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

function usePlanOffers({ purchases, subscription }: StorePurchaseApis, isBusy: Ref<boolean>) {
  const loaded = shallowRef<readonly PlanOffer[]>()
  const problem = ref<PurchaseNotice>()
  const plans = computed(() => subscription.known.value?.plans ?? [])
  const offers = computed(() => loaded.value && getOfferedPlans(plans.value, loaded.value))
  let loads = 0

  async function loadOffers(): Promise<void> {
    // Closing the dialog of Google is a return to the app too: loading then removes the text of the failed purchase.
    if (isBusy.value) return
    loads += 1
    const own = loads
    if (purchases.isUnconfirmed.value) await purchases.reportUnfinished()
    const products = new Set(plans.value.flatMap((one) => one.googlePlay?.productId ?? []))
    const found = await purchases.play.getOffers([...products])
    if (own !== loads) return
    loaded.value = found.ok ? found.value : []
    if (found.ok && problem.value === 'unavailable') problem.value = undefined
  }

  return { offers, problem, loadOffers }
}

function createPurchaseSteps(
  { purchases, subscription }: StorePurchaseApis,
  problem: Ref<PurchaseNotice | undefined>,
  isDropped: (order: PlanOrder) => boolean,
) {
  function hasSubscription(): boolean {
    const known = subscription.known.value?.subscription
    return known !== undefined && known !== null && known.state !== 'expired'
  }

  /** Reads the subscription again and says `notice` when the identity still has none. */
  async function stop(notice: PurchaseNotice | undefined): Promise<void> {
    await subscription.read()
    if (!hasSubscription()) problem.value = notice
  }

  /** Whether the Google account pays for nothing, so a purchase cannot be refused or paid twice. */
  async function checkAccount(): Promise<boolean> {
    const held = await purchases.reportUnfinished()
    if (!held.ok) {
      problem.value = 'unavailable'
      return false
    }
    if (purchases.isUnconfirmed.value) return false
    if (held.value.length === 0) return true
    const failure = await subscription.read()
    if (!hasSubscription()) problem.value = failure === '' ? 'otherIdentity' : 'unavailable'
    return false
  }

  async function reportPaid(purchaseToken: string): Promise<void> {
    const reported = await purchases.report(purchaseToken)
    if (reported.ok && reported.value === undefined) return
    await stop(reported.ok && reported.value === 'otherIdentity' ? 'otherIdentity' : undefined)
  }

  async function purchasePlan(order: PlanOrder): Promise<void> {
    const { id, googlePlay } = order.plan
    if (googlePlay === null || isDropped(order)) return
    const prepared = await purchases.prepare(id)
    if (!prepared.ok) return stop('unavailable')
    if (isDropped(order)) return
    const bought = await purchases.play.purchase({ ...googlePlay, purchaserId: prepared.value })
    if (!bought.ok) problem.value = 'unavailable'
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
  const { offers, problem, loadOffers } = usePlanOffers(apis, isBusy)
  const restoreProblem = ref('')
  const restorePurchases = createPurchaseRestore(apis.purchases, apis.subscription, restoreProblem)
  let waiting: PlanOrder | undefined
  let isClosed = false

  const isDropped = (order: Pick<PlanOrder, 'account'>): boolean =>
    isClosed || order.account !== apis.getAccount()
  const purchaseSteps = createPurchaseSteps(apis, problem, isDropped)
  const notice = computed(() => {
    if (apis.purchases.isUnconfirmed.value) return 'unconfirmed'
    return problem.value ?? (offers.value?.length === 0 ? 'unavailable' : undefined)
  })

  async function run(work: () => Promise<void>): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    await work().finally(() => {
      isBusy.value = false
    })
  }

  async function startOrder(order: PlanOrder): Promise<void> {
    problem.value = undefined
    restoreProblem.value = ''
    if (!(await purchaseSteps.checkAccount())) return
    if (apis.hasBackup()) return purchaseSteps.purchasePlan(order)
    waiting = order
    isAsked.value = true
  }

  async function restore(): Promise<void> {
    const account = apis.getAccount()
    restoreProblem.value = ''
    if (await restorePurchases(() => isDropped({ account }))) problem.value = undefined
  }

  function drop(): void {
    waiting = undefined
    isAsked.value = false
  }

  watch(apis.getAccount, () => {
    problem.value = undefined
    restoreProblem.value = ''
    drop()
  })
  onScopeDispose(() => {
    isClosed = true
  })

  return {
    offers,
    notice,
    isBusy,
    start: (plan) => run(() => startOrder({ plan, account: apis.getAccount() })),
    loadOffers,
    restore: () => run(restore),
    restoreProblem,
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
