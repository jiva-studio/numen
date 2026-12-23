/** One letter of a heard word, and how long it waits before it appears, in milliseconds. */
export interface TimedLetter {
  readonly letter: string
  readonly delay: number
}

/** The time between two letters. */
const LETTER_DELAY = 30

/** The longest time until the last letter starts, so the letters keep up with the speech. */
const LONGEST_DELAY = 210

const segmenter = new Intl.Segmenter()

/** Splits the parts of a heard text into letters that appear one after another. */
export function getTimedLetters(parts: readonly string[]): readonly (readonly TimedLetter[])[] {
  const words = parts.map((part) => Array.from(segmenter.segment(part), ({ segment }) => segment))
  const delay = Math.min(LETTER_DELAY, LONGEST_DELAY / words.flat().length)
  let position = 0
  return words.map((letters) => letters.map((letter) => ({ letter, delay: position++ * delay })))
}
