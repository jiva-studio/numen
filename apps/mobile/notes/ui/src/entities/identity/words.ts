/** The words the identity of the phone is shown with, as the desktop says them. */
export const WORDS = {
  invalidWords: 'Some words are not valid.',
  identityExists: 'This device already has an identity.',
  keyStoreFailed: 'The identity could not be saved. Check the screen lock of the phone.',
  chainOutdated:
    'The server has an older state of this account than your recovery kit, or none. Nothing was restored. Check the server and try again.',
  noKeptWords: 'This device keeps no recovery words.',
  restorePending: 'A restore is in progress on this device.',
  linkTextInvalid: 'This code is not a link of Numen.',
  linkActive: 'Another link is in progress.',
  lastDevice: 'The last device of the identity cannot be revoked.',
  revokeRaced: 'A device was added while you revoked. Check the list.',
  notAllowedThisDevice: 'This device cannot revoke itself.',
  readFailed: (reason: string): string => `The identity could not be read: ${reason}`,
  wordsHint: 'Save the 12 words outside this phone, in order: in a password manager, or on paper.',
  nobodyRecovers:
    'Neither Numen nor support can recover these words. If you lose the words and all your devices, you lose access to your cloud vaults.',
  share: 'Save',
  copy: 'Copy',
  recoveryWords: 'Recovery words',
} as const
