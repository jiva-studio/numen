/** The words of what does not work on the phone. */
export const WORDS = {
  syncProblem: 'Sync does not work',
  syncProblemReason: 'The cloud vaults could not be listed',
  backupTitle: 'Back up your identity',
  backupText:
    'Your identity is kept only on this phone. Check the recovery words to bring it back if this phone is lost.',
  paymentFailed: 'Payment failed',
  paymentFailedReason: 'The payment did not go through',
  paymentFailedText: (writesEnd: string): string =>
    `The payment did not go through. Changes keep syncing until ${writesEnd}; update the payment method to keep syncing.`,
  onHoldText:
    'The payment did not go through. Your vaults in the cloud can only be read. Update the payment method to sync again.',
  subscriptionEnded: 'Subscription ended',
  subscriptionEndedReason: 'Changes stay on this device',
  subscriptionEndedText: (deleteAt: string): string =>
    `Changes stay on this device. The cloud deletes your synced vaults on ${deleteAt}.`,
} as const
