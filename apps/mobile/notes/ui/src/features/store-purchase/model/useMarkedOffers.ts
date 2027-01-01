import { computed, ref, shallowRef, type Ref } from 'vue'
import type { SubscriptionApi, SubscriptionPlan } from '@/entities/subscription'
import type { StorePurchase } from '../api/store'
import type { StorePurchases } from '../api/storePurchases'
import {
  getOfferedPlans,
  markPlanChanges,
  type OfferedPlan,
  type PlanOffer,
} from '../lib/offeredPlans'
import { getPlanStart, getRunningPlan } from '../lib/planChange'

/**
 * The offers as the page shows them, over the purchases the store lists: as changes of the running plan when the
 * identity has one it can change. `hasOtherPurchase` is true while the store lists a purchase the identity is not known
 * to have; `isPaidForOther` is whether that keeps it from buying.
 */
export function useMarkedOffers(
  purchases: StorePurchases,
  { known }: SubscriptionApi,
  loaded: Readonly<Ref<readonly PlanOffer[] | undefined>>,
) {
  const { store } = purchases
  const listed = shallowRef<readonly StorePurchase[]>([])
  const hasOtherPurchase = ref(false)
  const running = computed(() => getRunningPlan(known.value, store.name))
  const offered = computed(() => loaded.value && getOfferedPlans(known.value?.plans ?? [], loaded.value))
  const offers = computed(() =>
    offered.value && running.value ? markOffers(offered.value, running.value) : offered.value,
  )

  function markOffers(
    plans: readonly OfferedPlan[],
    current: SubscriptionPlan,
  ): readonly OfferedPlan[] {
    const paid = listed.value.find((one) => one.productId === current.storeProduct?.productId)
    return markPlanChanges(plans, {
      current,
      nextProductId: paid?.nextProductId,
      getStart: (change) => getPlanStart(store.name, change),
    })
  }

  function applyPurchases(found: readonly StorePurchase[]): void {
    listed.value = found
    // The server can refuse a purchase for another identity before the store lists it as acknowledged.
    hasOtherPurchase.value = found.some((one) => one.isAcknowledged || hasOtherPurchase.value)
  }

  async function refreshPurchases(): Promise<void> {
    const found = await purchases.getPurchases()
    if (found.ok) applyPurchases(found.value)
  }

  return {
    offers,
    hasOtherPurchase,
    isPaidForOther: computed(() => hasOtherPurchase.value && !running.value),
    applyPurchases,
    refreshPurchases,
  }
}
