/** The words of a purchase in the store of the phone; those of the backup are the desktop's. */
export const WORDS = {
  unavailable: "Subscriptions can't be bought on this phone right now.",
  unconfirmed: 'Paid. The subscription is not confirmed yet; Numen tries again by itself.',
  otherIdentity:
    'This Google account already pays for the subscription of another identity. "Restore purchases" moves it here.',
  noSubscriptionFound: 'No subscription found for this Google account.',
  alreadySubscribed: 'This identity already has a subscription.',
  backupFirstTitle: 'Back up your identity first',
  backupFirstText:
    'Numen Sync and subscriptions belong to your identity. Without a backup, losing this device loses them.',
} as const
