/** The check of three recovery words: the positions it asks for and the words it finds wrong. */
import { describe, expect, it } from 'vitest'
import { RECOVERY_WORDS } from '@/shared/testing/identityCore'
import { findWrongPositions, pickPositions } from './wordsCheck'

describe('pickPositions', () => {
  it('asks for three different positions from 1 to 12, in their order', () => {
    const draws = [11, 0, 0]
    const positions = pickPositions((limit) => Math.min(draws.shift() ?? 0, limit - 1))

    expect(positions).toStrictEqual([1, 2, 12])
  })

  it('asks for other positions with other draws', () => {
    const draws = [6, 2, 8]

    expect(pickPositions((limit) => Math.min(draws.shift() ?? 0, limit - 1))).toStrictEqual([3, 7, 11])
  })
})

describe('findWrongPositions', () => {
  it('finds no wrong word when each word is the word of its position, case and spaces aside', () => {
    const answers = [
      { position: 3, word: ' Thank ' },
      { position: 7, word: 'worth' },
      { position: 11, word: 'ORBIT' },
    ]

    expect(findWrongPositions(RECOVERY_WORDS, answers)).toStrictEqual([])
  })

  it('finds the positions whose word is wrong or missing', () => {
    const answers = [
      { position: 3, word: 'thank' },
      { position: 7, word: 'wave' },
      { position: 11, word: '' },
    ]

    expect(findWrongPositions(RECOVERY_WORDS, answers)).toStrictEqual([7, 11])
  })
})
