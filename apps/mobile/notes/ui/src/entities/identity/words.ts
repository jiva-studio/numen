/** The words the identity of the phone is shown with, as the desktop says them. */
export const WORDS = {
  invalidWords: 'Some words are not valid.',
  identityExists: 'This device already has an identity.',
  keyStoreFailed: 'The identity could not be saved. Check the screen lock of the phone.',
  noKeptWords: 'This device keeps no recovery words.',
  linkTextInvalid: 'This code is not a link of Numen.',
  linkActive: 'Another link is in progress.',
  lastDevice: 'The last device of the identity cannot be revoked.',
  revokeRaced: 'A device was added while you revoked. Check the list.',
  notAllowedThisDevice: 'This device cannot revoke itself.',
  // Under the title of a failed action, where a longer text does not fit.
  clauses: {
    keyStoreFailed: 'the key was not saved, check the screen lock',
    lastDevice: 'this is the last device of the identity',
    revokeRaced: 'a device was just added, check the list',
    unknownDevice: 'the device was already removed',
  },
} as const
