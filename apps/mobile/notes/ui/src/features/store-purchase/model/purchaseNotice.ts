import type { PlayBillingFailure } from '../api/playBilling'

/**
 * Why a purchase or a restore gave no subscription: a failure of Google Play, a call Numen Account did not complete, a
 * paid purchase that waits for the account server, or a Google account without a subscription to restore.
 */
export type PurchaseNoticeReason =
  PlayBillingFailure | 'serverFailed' | 'unconfirmed' | 'noSubscriptionFound'

/** `message` is the text of Numen Account, given with `serverFailed`. */
export interface PurchaseNotice {
  readonly reason: PurchaseNoticeReason
  readonly message?: string
}

/** Whether Google Play gave no answer, so neither a purchase nor a restore can work. */
export const isStoreUnavailable = ({ reason }: PurchaseNotice): boolean =>
  reason === 'noConnection' || reason === 'billingUnavailable' || reason === 'failed'
