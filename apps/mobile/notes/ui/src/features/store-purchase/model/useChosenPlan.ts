import { shallowRef, watch, type ShallowRef } from 'vue'
import type { StoreApi } from '../api/store'

/** A plan the person chose on the page of the app in the store, by its product there. */
export interface PlanChoice {
  readonly productId: string
}

/**
 * The plan the person chose last on the page of the app in the store that `getStore` gives, until the page of the plans
 * asks about it or the person leaves that page. Stops listening with the scope that called it.
 */
export function useChosenPlan(
  getStore: () => StoreApi | undefined,
): ShallowRef<PlanChoice | null> {
  const chosen = shallowRef<PlanChoice | null>(null)
  watch(
    getStore,
    (store, _previous, onCleanup) => {
      if (!store) return
      onCleanup(
        store.events.watchPlanChoices((productId) => {
          chosen.value = { productId }
        }),
      )
    },
    { immediate: true },
  )
  return chosen
}
