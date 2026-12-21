/** The words of the backup of the recovery words the phone keeps until it is made. */
export const WORDS = {
  wrongWords: 'Some words are not valid.',
  checked: 'Recovery words checked',
  copied: 'Copied. The clipboard is cleared in a minute.',
  notShown: (reason: string): string => `The recovery words could not be shown: ${reason}`,
  notChecked: (reason: string): string => `The recovery words could not be checked: ${reason}`,
  notHandedOff: (reason: string): string => `The recovery words could not be saved: ${reason}`,
} as const
