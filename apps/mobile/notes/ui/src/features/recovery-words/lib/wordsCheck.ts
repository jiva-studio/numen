/** The check of three recovery words: the positions it asks for and the words it finds wrong. */
import type { WordAnswer } from '@/entities/identity'

const WORD_COUNT = 12
const CHECKED_COUNT = 3

/** A random whole number from 0 up to below `limit`, drawn without bias from the random source of the browser. */
export function drawBelow(limit: number): number {
  const range = 0x100000000
  const largest = range - (range % limit)
  const buffer = new Uint32Array(1)
  let value: number
  do {
    crypto.getRandomValues(buffer)
    value = buffer[0] ?? 0
  } while (value >= largest)
  return value % limit
}

/** Three different positions from 1 to 12, in their order, drawn with `draw`. */
export function pickPositions(draw: (limit: number) => number = drawBelow): readonly number[] {
  const pool = Array.from({ length: WORD_COUNT }, (_, index) => index + 1)
  const picked: number[] = []
  while (picked.length < CHECKED_COUNT) {
    const [position] = pool.splice(draw(pool.length), 1)
    if (position !== undefined) picked.push(position)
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
