import { describe, expect, it } from 'vitest'
import { isLongerWord, isSameWord, pairWords, splitWords } from './words'

const pair = (previous: string, next: string) => pairWords(splitWords(previous), splitWords(next))

describe('the words of a text', () => {
  it('hold the blank before them, and a blank at the end is apart', () => {
    expect(splitWords('buy  ripe peas ')).toEqual(['buy', '  ripe', ' peas', ' '])
    expect(splitWords('')).toEqual([])
  })

  it('are the same in another case or with other punctuation', () => {
    expect(isSameWord(' peas', ' Peas,')).toBe(true)
    expect(isSameWord('peas', 'pears')).toBe(false)
  })

  it('are longer when letters are added at the end, whatever mark the shorter one had', () => {
    expect(isLongerWord(' Поми.', ' Помимо')).toBe(true)
    expect(isLongerWord(' среднем.', ' среду.')).toBe(false)
  })
})

describe('the pairs of two texts', () => {
  it('put a word that replaces another one in its place', () => {
    expect(pair('buy ripe peas', 'buy red peas')).toEqual([0, 1, 2])
  })

  it('find the words that stay around one that is new', () => {
    expect(pair('buy peas and beans', 'buy green peas and beans')).toEqual([0, undefined, 1, 2, 3])
  })

  it('find the words that stay around one that is gone', () => {
    expect(pair('buy the green peas today', 'buy green peas now')).toEqual([0, 2, 3, 4])
  })

  it('find the longest run of words that stay between two changes', () => {
    expect(pair('one two three four five', 'six two three seven four eight')).toEqual([
      0,
      1,
      2,
      undefined,
      3,
      4,
    ])
  })

  it('leave words added at the end without a place', () => {
    expect(pair('buy ripe', 'buy red peas today')).toEqual([0, 1, undefined, undefined])
    expect(pair('', 'buy peas')).toEqual([undefined, undefined])
  })
})
