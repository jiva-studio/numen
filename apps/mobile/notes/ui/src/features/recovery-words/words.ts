/** The words of the recovery words the phone keeps behind its screen lock. */
export const WORDS = {
  title: 'Recovery words',
  notSaved: 'Recovery words not saved',
  notSavedHint:
    'Save the words outside this phone. They restore the identity when this phone is lost.',
  keptHint: 'The phone keeps the words behind its screen lock.',
  show: 'Show recovery words',
  done: 'Done',
  copied: 'Copied. The clipboard is cleared in a minute.',
  notKept: (reason: string): string =>
    `The recovery words could not be kept on this phone: ${reason}`,
  notShown: (reason: string): string => `The recovery words could not be shown: ${reason}`,
  notHandedOff: (reason: string): string => `The recovery words could not be saved: ${reason}`,
} as const
