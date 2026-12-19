/** The check of three recovery words: the positions it asks for and the words it finds wrong. */
import type { WordAnswer } from '@/entities/identity'

const WORD_COUNT = 12
const CHECKED_COUNT = 3

/** Three different positions from 1 to 12, in their order, drawn with `draw`. */
export function pickPositions(draw: (limit: number) => number): readonly number[] {
  const pool = Array.from({ length: WORD_COUNT }, (_, index) => index + 1)
  const picked: number[] = []
  while (picked.length < CHECKED_COUNT) {
    picked.push(...pool.splice(draw(pool.length), 1))
  }
  return picked.sort((a, b) => a - b)
}

/** The word as the core compares it: without the spaces around it and in lower case. */
export const normalizeWord = (word: string): string => word.trim().toLowerCase()

/** Compares each answer with the word at its position, case and spaces aside, as the core does. */
export const findWrongPositions = (
  words: readonly string[],
  answers: readonly WordAnswer[],
): readonly number[] =>
  answers
    .filter(({ position, word }) => normalizeWord(word) !== words[position - 1])
    .map(({ position }) => position)
