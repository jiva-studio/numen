import type { PlayBillingFailure } from '../api/playBilling'

/**
 * Why a purchase or a restore gave no subscription: a failure of Google Play, a call Numen Account did not complete, a
 * paid purchase that waits for the account server, a Google account that pays for another identity or for none, or an
 * identity that has a subscription already.
 */
export type PurchaseNoticeReason =
  | PlayBillingFailure
  | 'serverFailed'
  | 'unconfirmed'
  | 'otherIdentity'
  | 'noSubscriptionFound'
  | 'alreadySubscribed'

/** `message` is the text of Numen Account, given with `serverFailed`. */
export interface PurchaseNotice {
  readonly reason: PurchaseNoticeReason
  readonly message?: string
}
