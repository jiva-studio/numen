import { computed, shallowRef, watch, type ShallowRef } from 'vue'
import type { OfferedPlan } from '../lib/offeredPlans'
import type { PlanChoice } from './useChosenPlan'
import type { StorePurchaseState } from './useStorePurchase'

/**
 * The plan the page asks about before it is bought: the one the person tapped, which the page writes, or the one they
 * chose in the store, once it can be bought here. Taking the choice clears `chosen`.
 */
export function useAskedPlan(
  { offers, notice, isPaidForOtherIdentity, isBusy }: StorePurchaseState,
  chosen: ShallowRef<PlanChoice | null>,
): ShallowRef<OfferedPlan | null> {
  const asked = shallowRef<OfferedPlan | null>(null)
  const canBuy = computed(() => !notice.value && !isPaidForOtherIdentity.value && !isBusy.value)
  const chosenPlan = computed(() => {
    const choice = chosen.value
    if (choice === null || !canBuy.value) return undefined
    return offers.value?.find(
      (one) => one.standing === undefined && one.storeProduct?.productId === choice.productId,
    )
  })
  watch(
    chosenPlan,
    (plan) => {
      if (!plan) return
      asked.value = plan
      chosen.value = null
    },
    { immediate: true },
  )
  return asked
}
