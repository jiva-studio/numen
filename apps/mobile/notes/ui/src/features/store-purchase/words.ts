/** The words of a purchase in the store of the phone; those of the backup are the desktop's. */
import type { PurchaseNoticeReason } from './model/purchaseNotice'

export const WORDS = {
  notices: {
    noConnection: {
      title: "Can't reach Google Play",
      text: 'Check your internet connection and try again.',
    },
    billingUnavailable: {
      title: "Google Play doesn't allow purchases",
      text: 'Check the Google account, the payment method and updates in the Play Store. Your country or this phone may not allow purchases.',
    },
    notOffered: {
      title: 'No plans in Google Play',
      text: 'Check the account and country in the Play Store; the subscription may not be sold there.',
    },
    failed: {
      title: "Purchases aren't available right now",
      text: "The reason isn't known. Try again later.",
    },
    serverFailed: {
      title: "Numen couldn't complete the request",
      text: 'Try again later. You were not charged.',
    },
    unconfirmed: {
      title: 'Paid, waiting for confirmation',
      text: "Numen tries again by itself. You don't need to pay again.",
    },
    noSubscriptionFound: {
      title: 'No subscription found',
      text: 'If you paid with another Google account, switch to it in the Play Store and try again.',
    },
  } satisfies Record<PurchaseNoticeReason, { title: string; text: string }>,
  ok: 'OK',
  backupFirstTitle: 'Back up your identity first',
  backupFirstText:
    'Numen Sync and subscriptions belong to your identity. Without a backup, losing this device loses them.',
} as const
