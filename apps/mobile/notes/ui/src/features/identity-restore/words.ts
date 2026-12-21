/** The words of a restore of the identity from its recovery words, as the desktop says them. */
export const WORDS = {
  wordsSoFar: (count: number): string => `${count} of 12 words`,
  wordsOverCount: (count: number): string =>
    `${count} words: the recovery words are 12. Remove the extra words.`,
  restoreWaiting:
    'The account server has not answered yet. The restore is kept on this device and finishes when the server answers. You can wait, or restore again.',
} as const
