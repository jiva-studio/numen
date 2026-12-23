import type { Ref } from 'vue'
import type { SubscriptionApi } from '@/entities/subscription'
import type { StorePurchases } from '../api/storePurchases'
import { WORDS } from '../words'

/**
 * The move of a subscription the Google account pays for to the identity of the phone. It tries the purchases from the
 * newest, writes to `restoreProblem` why none moved, and returns whether one did. It ends without a text once
 * `isDropped` is true.
 */
export function createPurchaseRestore(
  purchases: StorePurchases,
  subscription: SubscriptionApi,
  restoreProblem: Ref<string>,
) {
  return async (isDropped: () => boolean): Promise<boolean> => {
    const listed = await purchases.play.getPurchases()
    if (isDropped()) return false
    if (!listed.ok) {
      restoreProblem.value = WORDS.unavailable
      return false
    }
    for (const { purchaseToken } of [...listed.value].sort(
      (a, b) => b.purchasedAt - a.purchasedAt,
    )) {
      const restored = await purchases.restore(purchaseToken)
      if (isDropped()) return false
      if (!restored.ok) {
        restoreProblem.value = restored.error
        return false
      }
      if (restored.value === undefined) return true
      if (restored.value === 'alreadySubscribed') {
        await subscription.read()
        if (!isDropped()) restoreProblem.value = WORDS.alreadySubscribed
        return false
      }
    }
    restoreProblem.value = WORDS.noSubscriptionFound
    return false
  }
}
