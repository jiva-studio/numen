import { shallowRef } from 'vue'
import type { WordAnswer } from '@/entities/identity'
import { findWrongPositions, normalizeWord, pickPositions } from '../lib/wordsCheck'

/**
 * The check of three recovery words: the positions `draw` picks, the words typed for them, and the positions whose
 * word is wrong. Typing a word again takes its mark off.
 */
export function useWordsCheck(draw: (limit: number) => number) {
  const positions = shallowRef<readonly number[]>([])
  const entered = shallowRef<Readonly<Record<number, string>>>({})
  const wrong = shallowRef<readonly number[]>([])

  function pick(): void {
    positions.value = pickPositions(draw)
    entered.value = {}
    wrong.value = []
  }

  function clear(): void {
    positions.value = []
    entered.value = {}
    wrong.value = []
  }

  function setEntered(position: number, word: string): void {
    entered.value = { ...entered.value, [position]: word }
    wrong.value = wrong.value.filter((one) => one !== position)
  }

  const readAnswers = (): readonly WordAnswer[] =>
    positions.value.map((position) => ({
      position,
      word: normalizeWord(entered.value[position] ?? ''),
    }))

  /** The answers when every word matches `words`; undefined with the wrong positions marked otherwise. */
  function readRightAnswers(words: readonly string[]): readonly WordAnswer[] | undefined {
    const answers = readAnswers()
    wrong.value = findWrongPositions(words, answers)
    return wrong.value.length > 0 ? undefined : answers
  }

  return { positions, entered, wrong, pick, clear, setEntered, readRightAnswers }
}
