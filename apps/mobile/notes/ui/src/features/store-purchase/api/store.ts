/** The store of the phone: what it sells, the purchases of its account, and its pages for a subscription. */
import type { Result } from '@numen/result'
import type { StoreName } from '@/entities/subscription'
import type { PlanOffer } from '../lib/offeredPlans'
import type { PlanChange, PlanStart } from '../lib/planChange'

/**
 * Why the store did not answer: it cannot be reached, it allows no purchases on this phone or for this account, it does
 * not sell the product here, or another error.
 */
export type StoreFailureReason = 'noConnection' | 'billingUnavailable' | 'notOffered' | 'failed'

/** `message` is the error of the store, given with `failed` when the plugin tells it. */
export interface StoreFailure {
  readonly reason: StoreFailureReason
  readonly message?: string
}

/** The paid purchase a new one takes the place of. */
interface ReplacedPurchase {
  readonly productId: string
  readonly purchaseToken: string
  readonly change: PlanChange
}

/**
 * The offer to buy, and the id of the account server that the store keeps with the purchase. `replaced` is given for a
 * change of the plan.
 */
export interface PurchaseRequest {
  readonly productId: string
  readonly basePlanId: string
  readonly purchaserId: string
  readonly replaced?: ReplacedPurchase
}

/**
 * Names a purchase: `purchaseId` stays the same for as long as the subscription runs, `purchaseToken` is what the account
 * server checks with the store and may differ between two reads of one purchase.
 */
export interface PurchaseReference {
  readonly purchaseId: string
  readonly purchaseToken: string
}

/**
 * A paid subscription of the store account, one on hold too; `purchasedAt` is in Unix milliseconds. `nextProductId` is
 * the product it renews as, given when that is another one.
 */
export interface StorePurchase extends PurchaseReference {
  readonly productId: string
  readonly nextProductId?: string
  readonly isAcknowledged: boolean
  readonly purchasedAt: number
}

/** How a purchase ended; a `pending` one waits for an approval outside the app. */
export type PurchaseResult =
  | { readonly result: 'purchased'; readonly purchase: PurchaseReference }
  | { readonly result: 'pending' }
  | { readonly result: 'cancelled' }

/** What the store tells the app by itself; each watch returns its stop. */
interface StoreEvents {
  /** Calls `listener` on each purchase no running `purchase` waits for. */
  watchPurchases(listener: () => void): () => void
  /** Calls `listener` with the product of each plan chosen on the page of the app in the store. */
  watchPlanChoices(listener: (productId: string) => void): () => void
}

export interface StoreApi {
  readonly name: StoreName
  /** Leaves out a product the store does not return. */
  getOffers(productIds: readonly string[]): Promise<Result<PlanOffer[], StoreFailure>>
  /**
   * Opens the sheet of the store. A change that starts `atPeriodEnd` resolves with the purchase that runs until then.
   */
  purchase(request: PurchaseRequest): Promise<Result<PurchaseResult, StoreFailure>>
  getPlanStart(change: PlanChange): PlanStart
  getPurchases(): Promise<Result<StorePurchase[], StoreFailure>>
  /** Asks the store again for the purchases of its account. The store may ask for a password. */
  syncPurchases(): Promise<Result<undefined, StoreFailure>>
  /** Tells the store that the purchase was handled. Never rejects. */
  finishPurchase(purchaseId: string): Promise<void>
  /**
   * Opens where the person changes or cancels the subscription of the product, or all their subscriptions when the
   * product is not known (empty). Resolves with `returned` when they are back, or at once when that is not known.
   */
  openManagement(productId: string): Promise<Result<'returned' | undefined, StoreFailure>>
  /** Opens where the person changes how the subscription of the product is paid; resolves at once. */
  openPaymentMethod(productId: string): Promise<Result<undefined, StoreFailure>>
  readonly events: StoreEvents
}
