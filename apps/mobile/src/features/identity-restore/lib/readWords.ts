import { WORDS } from '../words'

/** The number of a numbered list in front of a word: "1." or "1)". */
const NUMBERING = /^\d+[.)]?$/

/**
 * The words of a text a person typed or pasted: separated by spaces, commas or new lines, without the numbers of a
 * numbered list, in lower case.
 */
export function readWords(text: string): string[] {
  return text
    .toLowerCase()
    .split(/[\s,]+/)
    .filter((word) => word !== '' && !NUMBERING.test(word))
}

/** The count of the words typed so far, or the note that there are too many; empty for no word. */
export function getWordCountNote(text: string): string {
  const count = readWords(text).length
  if (count === 0) return ''
  return count > 12 ? WORDS.wordsOverCount(count) : WORDS.wordsSoFar(count)
}
