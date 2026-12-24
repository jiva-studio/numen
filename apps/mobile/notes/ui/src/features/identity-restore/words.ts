/** The words of a restore of the identity from its recovery words, as the desktop says them. */
export const WORDS = {
  invalidWords: 'Some words are not valid.',
  notRestored: 'Identity not restored',
  notRead: 'Identity not read',
  wordsSoFar: (count: number): string => `${count} of 12 words`,
  wordsOverCount: (count: number): string =>
    `${count} words: the recovery words are 12. Remove the extra words.`,
} as const
