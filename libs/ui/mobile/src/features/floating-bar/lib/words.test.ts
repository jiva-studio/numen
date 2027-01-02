import { describe, expect, it } from 'vitest'
import { isLongerWord, isSameWord, pairWords, splitWords } from './words'

const pair = (previous: string, next: string) => pairWords(splitWords(previous), splitWords(next))

describe('the words of a text', () => {
  it('hold the blank before them, and a blank at the end is apart', () => {
    expect(splitWords('buy  ripe peas ')).toEqual(['buy', '  ripe', ' peas', ' '])
    expect(splitWords('  buy   ripe\tpeas  ')).toEqual(['  buy', '   ripe', '\tpeas', '  '])
    expect(splitWords('')).toEqual([])
  })

  it('are the same in another case or with other punctuation', () => {
    expect(isSameWord(' peas', ' Peas,')).toBe(true)
    expect(isSameWord('peas', 'pears')).toBe(false)
    expect(isSameWord('Straße', 'Strasse')).toBe(false)
    expect(isSameWord('cafe\u0301', 'cafe')).toBe(false)
    expect(isSameWord(' 2.', '2')).toBe(true)
  })

  it('are longer when letters are added at the end, whatever mark the shorter one had', () => {
    expect(isLongerWord(' Поми.', ' Помимо')).toBe(true)
    expect(isLongerWord(' среднем.', ' среду.')).toBe(false)
  })
})

describe('the pairs of two texts', () => {
  it('keeps both ends around a replacement with an extra word', () => {
    expect(pair('one two three four', 'one red blue three four')).toStrictEqual([
      0,
      1,
      undefined,
      2,
      3,
    ])
    expect(pair('one red blue three four', 'one two three four')).toStrictEqual([0, 1, 3, 4])
  })

  it('keeps the first occurrence of a repeated word before an insertion', () => {
    expect(pair('red red', 'red blue red red')).toStrictEqual([0, undefined, undefined, 1])
    expect(pair('red red', 'red red red')).toStrictEqual([0, 1, undefined])
    expect(pair('red red red', 'red red')).toStrictEqual([0, 1])
  })

  it('matches a word after an insertion in the middle of two edits', () => {
    expect(pair('a b c', 'x y b z')).toStrictEqual([0, undefined, 1, 2])
    expect(pair('a b c', 'x b y c')).toStrictEqual([0, 1, undefined, 2])
  })

  it('matches a repeated last word without taking a different word before it', () => {
    expect(pair('red blue red', 'blue red red')).toStrictEqual([1, undefined, 2])
    expect(pair('blue red red', 'red blue red')).toStrictEqual([1, undefined, 2])
  })

  it('keeps the earlier word of the new text when two words exchange places', () => {
    expect(pair('one two three four', 'one three two four')).toStrictEqual([0, 2, undefined, 3])
  })

  it('matches a common middle after unequal edits on both sides', () => {
    expect(pair('a b c d e', 'x y b c z')).toStrictEqual([0, undefined, 1, 2, 3])
    expect(pair('x y b c z', 'a b c d e')).toStrictEqual([0, 2, 3, 4, undefined])
    expect(pair('a b c d', 'x c b z')).toStrictEqual([0, 2, 3, undefined])
  })

  it('leaves no pairs for an empty next text', () => {
    expect(pair('one two', '')).toStrictEqual([])
    expect(pair('', '')).toStrictEqual([])
  })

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
