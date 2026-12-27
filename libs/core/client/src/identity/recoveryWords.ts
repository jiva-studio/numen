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
