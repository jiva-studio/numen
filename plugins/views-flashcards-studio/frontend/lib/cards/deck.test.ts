/** What a deck evaluates to, as plain values. No DOM, no measurement. */
import { describe, expect, it } from 'vitest'
import { DECK_WORDS, getBlanks, getCardFieldValues, NO_DECK_PROBLEMS } from './deck'

describe('getCardFieldValues', () => {
  const FIELDS = ['Height', 'Weight']

  it('lays the values in the order the card model asks for them', () => {
    const filled = [
      { field: 'Weight', text: 'heavy' },
      { field: 'Height', text: 'tall' },
    ]
    expect(getCardFieldValues(filled, FIELDS).map((each) => each.field)).toEqual(FIELDS)
  })

  it('remains a field the card leaves out empty', () => {
    expect(getCardFieldValues([{ field: 'Height', text: 'tall' }], FIELDS)[1]).toEqual({
      field: 'Weight',
      text: '',
      isDeclared: true,
    })
  })

  it('keeps a value the card model does not name, after the rest', () => {
    const filled = [{ field: 'Colour', text: 'brown' }]
    expect(getCardFieldValues(filled, FIELDS)).toHaveLength(3)
    expect(getCardFieldValues(filled, FIELDS)[2]).toEqual({
      field: 'Colour',
      text: 'brown',
      isDeclared: false,
    })
  })

  it('remains every value of a field the card writes more than once', () => {
    const filled = [
      { field: 'Height', text: 'tall' },
      { field: 'Height', text: 'taller' },
    ]
    expect(getCardFieldValues(filled, FIELDS)).toEqual([
      { field: 'Height', text: 'tall', isDeclared: true },
      { field: 'Height', text: 'taller', isDeclared: true },
      { field: 'Weight', text: '', isDeclared: true },
    ])
  })

  it('lays out nothing for a card model naming nothing and a card holding nothing', () => {
    expect(getCardFieldValues([], [])).toEqual([])
  })

  it('lays a name the card model declares twice out once, where it first remains', () => {
    const filled = [{ field: 'Height', text: 'tall' }]
    expect(getCardFieldValues(filled, ['Height', 'Weight', 'Height'])).toEqual([
      { field: 'Height', text: 'tall', isDeclared: true },
      { field: 'Weight', text: '', isDeclared: true },
    ])
  })
})

describe('getBlanks', () => {
  it('remains every field of a card model empty', () => {
    expect(getBlanks(['A', 'B'])).toEqual([
      { field: 'A', text: '' },
      { field: 'B', text: '' },
    ])
  })
})

describe('DECK_WORDS', () => {
  it('names the card model a card asks for, where it asks for one', () => {
    expect(DECK_WORDS.describeUnknown(null)).toBe('Cut by no card model')
    expect(DECK_WORDS.describeUnknown('Animal')).toBe('No card model called Animal')
  })
})

describe('NO_DECK_PROBLEMS', () => {
  it('remains for every caller at once, so nothing can be put into it', () => {
    const problems = NO_DECK_PROBLEMS.at as Map<string, readonly string[]>
    expect(() => problems.set('llama', ['put here by one caller'])).toThrow()
    expect(NO_DECK_PROBLEMS.at.size).toBe(0)

    const underItem = NO_DECK_PROBLEMS.under as Map<string, ReadonlyMap<string, readonly string[]>>
    expect(() => underItem.set('llama', new Map())).toThrow()
    expect(NO_DECK_PROBLEMS.under.size).toBe(0)
  })
})
