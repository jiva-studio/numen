import type { StoreFailure } from '../api/store'

/**
 * Why a purchase or a restore gave no subscription: a failure of the store, a call Numen Account did not complete, a
 * purchase that waits for an approval outside the app, a paid one that waits for the account server, or a store account
 * without a subscription to restore.
 */
type PurchaseNoticeReason =
  | StoreFailure
  | 'serverFailed'
  | 'pending'
  | 'unconfirmed'
  | 'noSubscriptionFound'

/** `message` is the text of Numen Account, given with `serverFailed`. */
export interface PurchaseNotice {
  readonly reason: PurchaseNoticeReason
  readonly message?: string
}

/** Whether the store gave no answer, so neither a purchase nor a restore can work. */
export const isStoreUnavailable = ({ reason }: PurchaseNotice): boolean =>
  reason === 'noConnection' || reason === 'billingUnavailable' || reason === 'failed'
