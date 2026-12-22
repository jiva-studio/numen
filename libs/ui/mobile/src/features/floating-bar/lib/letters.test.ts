import { describe, expect, it } from 'vitest'
import { getTimedLetters } from './letters'

describe('the letters of heard words', () => {
  it('start one after another across the words', () => {
    expect(getTimedLetters(['Buy', ' ', 'it'])).toEqual([
      [
        { letter: 'B', delay: 0 },
        { letter: 'u', delay: 30 },
        { letter: 'y', delay: 60 },
      ],
      [{ letter: ' ', delay: 90 }],
      [
        { letter: 'i', delay: 120 },
        { letter: 't', delay: 150 },
      ],
    ])
  })

  it('start closer together when many words arrive at once', () => {
    const letters = getTimedLetters(['a'.repeat(21)]).flat()
    expect(letters[1]?.delay).toBe(10)
    expect(letters.at(-1)?.delay).toBe(200)
  })

  it('keep a letter and its accent together', () => {
    expect(getTimedLetters(['e\u0301a']).flat()).toHaveLength(2)
  })
})
