import type { StoreFailureReason } from '../api/store'

/** The call that did not answer in time: the plans of the account server, or the offers or the purchases of the store. */
export type TimeoutReason = 'plansTimedOut' | 'offersTimedOut' | 'purchasesTimedOut'

/**
 * Why a purchase or a restore gave no subscription: a failure of the store, a call Numen Account did not complete, an
 * account server without plans for the store of the phone, a call that did not answer in time, a purchase that waits for
 * an approval outside the app, a paid one that waits for the account server, or a store account without a subscription to
 * restore.
 */
type PurchaseNoticeReason =
  | StoreFailureReason
  | TimeoutReason
  | 'serverFailed'
  | 'noServerPlans'
  | 'pending'
  | 'unconfirmed'
  | 'noSubscriptionFound'

/** `message` is the text of Numen Account, given with `serverFailed`, or the error of the store, given with `failed`. */
export interface PurchaseNotice {
  readonly reason: PurchaseNoticeReason
  readonly message?: string
}

const STORE_UNAVAILABLE: readonly PurchaseNoticeReason[] = [
  'noConnection',
  'billingUnavailable',
  'failed',
  'offersTimedOut',
  'purchasesTimedOut',
]

/** Whether the store gave no answer, so neither a purchase nor a restore can work. */
export const isStoreUnavailable = ({ reason }: PurchaseNotice): boolean =>
  STORE_UNAVAILABLE.includes(reason)
