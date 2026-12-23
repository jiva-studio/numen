import { computed, ref, shallowRef, type Ref } from 'vue'
import type { Result } from '@numen/result'
import type { SubscriptionApi } from '@/entities/subscription'
import type { PlayBillingFailure } from '../api/playBilling'
import type { StorePurchases } from '../api/storePurchases'
import { getOfferedPlans, type PlanOffer } from '../lib/offeredPlans'
import type { PurchaseNotice } from './purchaseNotice'

interface PlanOfferApis {
  readonly purchases: StorePurchases
  readonly subscription: SubscriptionApi
}

const getFailure = (answer: Result<unknown, PlayBillingFailure>): PlayBillingFailure | undefined =>
  answer.ok ? undefined : answer.error

/**
 * The plans Google sells and what the page shows without them. `problem` is why the last purchase failed, and
 * `hasOtherPurchase` is true while Google lists a purchase of another identity; the steps of a purchase write both.
 * `loadOffers` does nothing while `isBusy` is true.
 */
export function usePlanOffers(
  { purchases, subscription }: PlanOfferApis,
  isBusy: Readonly<Ref<boolean>>,
) {
  const loaded = shallowRef<readonly PlanOffer[]>()
  const failure = ref<PlayBillingFailure>()
  const problem = ref<PurchaseNotice>()
  const hasOtherPurchase = ref(false)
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
    const [found, listed] = await Promise.all([
      purchases.play.getOffers([...products]),
      purchases.getPurchases(),
    ])
    if (own !== loads) return
    loaded.value = found.ok ? found.value : []
    failure.value = getFailure(found) ?? getFailure(listed)
    problem.value = undefined
    if (listed.ok) {
      // The server can refuse a purchase for another identity before Google lists it as acknowledged.
      hasOtherPurchase.value = listed.value.some(
        (one) => one.isAcknowledged || hasOtherPurchase.value,
      )
    }
  }

  function clearOffers(): void {
    loads += 1
    loaded.value = undefined
    failure.value = undefined
    hasOtherPurchase.value = false
  }

  const notice = computed<PurchaseNotice | undefined>(() => {
    if (purchases.isUnconfirmed.value) return { reason: 'unconfirmed' }
    if (problem.value) return problem.value
    if (failure.value) return { reason: failure.value }
    if (hasOtherPurchase.value) return undefined
    return offers.value?.length === 0 ? { reason: 'notOffered' } : undefined
  })
  const isPaidForOtherIdentity = computed(() => hasOtherPurchase.value && !notice.value)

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
