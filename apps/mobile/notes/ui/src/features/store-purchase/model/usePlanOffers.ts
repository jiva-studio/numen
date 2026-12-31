import { computed, onScopeDispose, ref, shallowRef, type Ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { asFailure, asValue, type Result } from '@numen/result'
import type { SubscriptionApi } from '@/entities/subscription'
import type { StorePurchases } from '../api/storePurchases'
import { getOfferedPlans, type PlanOffer } from '../lib/offeredPlans'
import type { PurchaseNotice, TimeoutReason } from './purchaseNotice'

interface PlanOfferApis {
  readonly purchases: StorePurchases
  readonly subscription: SubscriptionApi
  readonly timer: Timer
}

const LOAD_LIMIT_MS = 20_000

const getFailure = (answer: Result<unknown, PurchaseNotice>): PurchaseNotice | undefined =>
  answer.ok ? undefined : answer.error

/** The products of the known plans. The plans are read again while none has a product in the store of the phone. */
async function readProducts(
  subscription: SubscriptionApi,
): Promise<Result<readonly string[], PurchaseNotice>> {
  const listProducts = (): readonly string[] => {
    const plans = subscription.known.value?.plans ?? []
    return [...new Set(plans.flatMap((one) => one.storeProduct?.productId ?? []))]
  }
  if (listProducts().length > 0) return asValue(listProducts())
  const message = await subscription.read()
  if (listProducts().length > 0) return asValue(listProducts())
  return asFailure(
    message === '' ? { reason: 'noServerPlans' } : { reason: 'serverFailed', message },
  )
}

/**
 * The plans the store sells and what the page shows without them. `problem` is why the last purchase failed, and
 * `hasOtherPurchase` is true while the store lists a purchase of another identity; the steps of a purchase write both.
 * `loadOffers` does nothing while `isBusy` is true. When no offers are known 20 seconds after its start, the notice names
 * the call that did not answer; a later answer still replaces it.
 */
export function usePlanOffers(
  { purchases, subscription, timer }: PlanOfferApis,
  isBusy: Readonly<Ref<boolean>>,
) {
  const loaded = shallowRef<readonly PlanOffer[]>()
  const failure = ref<PurchaseNotice>()
  const problem = ref<PurchaseNotice>()
  const hasOtherPurchase = ref(false)
  const plans = computed(() => subscription.known.value?.plans ?? [])
  const offers = computed(() => loaded.value && getOfferedPlans(plans.value, loaded.value))
  let loads = 0
  let limit: number | undefined
  let awaited: TimeoutReason = 'purchasesTimedOut'

  function stopLimit(): void {
    if (limit !== undefined) timer.stop(limit)
    limit = undefined
  }

  function startLimit(): void {
    // A load that replaces a running one keeps its limit.
    if (limit !== undefined) return
    limit = timer.start(() => {
      limit = undefined
      if (loaded.value === undefined) failure.value = { reason: awaited }
    }, LOAD_LIMIT_MS)
  }

  async function loadOffers(): Promise<void> {
    // Closing the dialog of the store is a return to the app too: loading then removes the text of the failed purchase.
    if (isBusy.value) return
    loads += 1
    const own = loads
    const setAwaited = (reason: TimeoutReason): void => {
      if (own === loads) awaited = reason
    }
    setAwaited('purchasesTimedOut')
    startLimit()
    if (purchases.isUnconfirmed.value) await purchases.reportUnfinished()
    setAwaited('plansTimedOut')
    const products = await readProducts(subscription)
    setAwaited('offersTimedOut')
    const listing = purchases.getPurchases()
    const found = products.ok ? await purchases.store.getOffers(products.value) : products
    setAwaited('purchasesTimedOut')
    const listed = await listing
    if (own !== loads) return
    stopLimit()
    loaded.value = found.ok ? found.value : []
    failure.value = getFailure(found) ?? getFailure(listed)
    problem.value = undefined
    if (listed.ok) {
      // The server can refuse a purchase for another identity before the store lists it as acknowledged.
      hasOtherPurchase.value = listed.value.some(
        (one) => one.isAcknowledged || hasOtherPurchase.value,
      )
    }
  }

  function clearOffers(): void {
    loads += 1
    stopLimit()
    loaded.value = undefined
    failure.value = undefined
    hasOtherPurchase.value = false
  }

  const notice = computed<PurchaseNotice | undefined>(() => {
    if (purchases.isUnconfirmed.value) return { reason: 'unconfirmed' }
    if (problem.value) return problem.value
    if (failure.value) return failure.value
    if (hasOtherPurchase.value) return undefined
    return offers.value?.length === 0 ? { reason: 'notOffered' } : undefined
  })
  const isPaidForOtherIdentity = computed(() => hasOtherPurchase.value && !notice.value)
  onScopeDispose(stopLimit)

  return {
    offers,
    notice,
    isPaidForOtherIdentity,
    problem,
    hasOtherPurchase,
    loadOffers,
    clearOffers,
  }
}
