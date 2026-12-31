import english from '../../../../shared/identity/english.txt?raw'

const RECOVERY_WORDS = new Set(english.trim().split(/\s+/))

/** Whether each normalized word belongs to the recovery vocabulary of the core. */
export const hasKnownRecoveryWords = (words: readonly string[]): boolean =>
  words.every((word) => RECOVERY_WORDS.has(word))

/** The number of a numbered list in front of a word, alone or attached to it: "1", "1.", "1)" or "1:". */
const NUMBERING = /^\d+[.):]?/

/**
 * The recovery words of a text a person typed or pasted: separated by white space or commas, without the numbers of a
 * numbered list, in lower case.
 */
export const parseRecoveryWords = (text: string): string[] =>
  text
    .split(/[\s,]+/)
    .map((word) => word.replace(NUMBERING, '').toLowerCase())
    .filter((word) => word !== '')
