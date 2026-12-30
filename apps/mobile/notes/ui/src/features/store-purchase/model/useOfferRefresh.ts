import { onScopeDispose, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { watchScreenShown } from '@/shared/api/screen'
import type { SubscriptionPlan } from '@/entities/subscription'
import type { StorePurchaseState } from './useStorePurchase'

/**
 * Loads the offers at once, again when `getPlans` gives plans of other products, and on each return to the app.
 * Stops with the scope that called it.
 */
export function useOfferRefresh(
  purchase: StorePurchaseState,
  getPlans: () => readonly SubscriptionPlan[],
): void {
  const load = (): void => runInBackground(purchase.loadOffers(), reportFailure)
  const getProducts = (): string =>
    getPlans()
      .map((one) => one.storeProduct?.productId ?? '')
      .join()
  watch(getProducts, load, { immediate: true })
  onScopeDispose(watchScreenShown(load))
}
