import { asFailure, asValue, type Result } from '@numen/result'
import type { StoreName, SubscriptionApi } from '@/entities/subscription'
import type { PurchaseRequest, StorePurchase } from '../api/store'
import type { OfferedPlan } from '../lib/offeredPlans'
import { getPlanChange, getRunningPlan } from '../lib/planChange'
import type { PurchaseNotice } from './purchaseNotice'

export type ReplacedPurchase = NonNullable<PurchaseRequest['replaced']>

/** The change of the plan `currentId` to `plan`, and the purchases the store lists. */
interface ChangeOrder {
  readonly plan: OfferedPlan
  readonly currentId: string
  readonly listed: readonly StorePurchase[]
}

/**
 * The purchase the change replaces, undefined when the subscription is no longer the one the person saw. Fails when the
 * store account does not pay for it: the store would sell a second subscription.
 */
export async function findReplacedPurchase(
  { plan, currentId, listed }: ChangeOrder,
  subscription: SubscriptionApi,
  storeName: StoreName,
): Promise<Result<ReplacedPurchase | undefined, PurchaseNotice>> {
  const getCurrentPlan = () => getRunningPlan(subscription.known.value, storeName)
  const findPaid = () =>
    listed.find((one) => one.productId === getCurrentPlan()?.storeProduct?.productId)
  if (!findPaid()) await subscription.read()
  const current = getCurrentPlan()
  if (current?.id !== currentId) return asValue(undefined)
  const paid = findPaid()
  if (!paid) return asFailure({ reason: 'noSubscriptionFound' })
  const { productId, purchaseToken } = paid
  return asValue({ productId, purchaseToken, change: getPlanChange(current, plan) })
}
