/** The words of a restore of the identity from its recovery words, as the desktop says them. */
export const WORDS = {
  title: 'Restore from words',
  hint: 'Enter your 12 recovery words.',
  field: 'Recovery words',
  restore: 'Restore',
  restoring: 'Restoring…',
  cancel: 'Cancel',
  wordsSoFar: (count: number): string => `${count} of 12 words`,
  wordsOverCount: (count: number): string =>
    `${count} words: the recovery words are 12. Remove the extra words.`,
} as const
