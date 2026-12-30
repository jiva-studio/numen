import type { Ref } from 'vue'
import type { SubscriptionApi } from '@/entities/subscription'
import type { StoreApi } from '../api/store'
import type { StorePurchases } from '../api/storePurchases'
import type { PurchaseNotice } from './purchaseNotice'

/** The purchases of the store account, after a sync when the store lists none. Syncs nothing once `isDropped` is true. */
async function readPurchases(
  store: StoreApi,
  isDropped: () => boolean,
): ReturnType<StoreApi['getPurchases']> {
  const listed = await store.getPurchases()
  if (!listed.ok || listed.value.length > 0 || isDropped()) return listed
  const synced = await store.syncPurchases()
  return synced.ok ? store.getPurchases() : synced
}

/**
 * The move of a subscription the store account pays for to the identity of the phone. It tries the purchases from the
 * newest and writes to `restoreNotice` why none moved. When the identity has a subscription already, it only reads that
 * one again. It ends without a notice once `isDropped` is true.
 */
export function createPurchaseRestore(
  purchases: StorePurchases,
  subscription: SubscriptionApi,
  restoreNotice: Ref<PurchaseNotice | undefined>,
) {
  return async (isDropped: () => boolean): Promise<void> => {
    const listed = await readPurchases(purchases.store, isDropped)
    if (isDropped()) return
    if (!listed.ok) {
      restoreNotice.value = { reason: listed.error }
      return
    }
    for (const purchase of [...listed.value].sort((a, b) => b.purchasedAt - a.purchasedAt)) {
      const restored = await purchases.restore(purchase)
      if (isDropped()) return
      if (!restored.ok) {
        restoreNotice.value = { reason: 'serverFailed', message: restored.error }
        return
      }
      if (restored.value === undefined) return
      if (restored.value === 'alreadySubscribed') {
        const failure = await subscription.read()
        if (failure !== '' && !isDropped()) {
          restoreNotice.value = { reason: 'serverFailed', message: failure }
        }
        return
      }
    }
    restoreNotice.value = { reason: 'noSubscriptionFound' }
  }
}
