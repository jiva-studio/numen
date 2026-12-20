/** The words the identity of the phone is shown with, as the desktop says them. */
export const WORDS = {
  invalidWords: 'Some words are not valid.',
  identityExists: 'This device already has an identity.',
  keyStoreFailed: 'The identity could not be saved. Check the screen lock of the phone.',
  noKeptWords: 'This device keeps no recovery words.',
  restorePending: 'This device has not joined the other devices of its identity yet.',
  readFailed: (reason: string): string => `The identity could not be read: ${reason}`,
  wordsHint: 'Save the 12 words outside this phone, in order: in a password manager, or on paper.',
  nobodyRecovers:
    'Neither Numen nor support can recover these words. If you lose the words and all your devices, you lose access to your cloud vaults.',
  share: 'Save',
  copy: 'Copy',
  recoveryWords: 'Recovery words',
} as const
