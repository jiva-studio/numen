/**
 * The merge of two changes of one text, as plain text.
 */
import { describe, expect, it } from 'vitest'
import { mergeText } from './mergeText'

const LIST = 'milk\nbread\ntea\n'

describe('mergeText', () => {
  it.each([
    ['only mine is changed', LIST, 'milk, eggs\nbread\ntea\n', LIST, 'milk, eggs\nbread\ntea\n'],
    ['only theirs is changed', LIST, LIST, 'milk\nbread\ntea, salt\n', 'milk\nbread\ntea, salt\n'],
    [
      'the lines are apart',
      LIST,
      'milk, eggs\nbread\ntea\n',
      'milk\nbread\ntea, salt\n',
      'milk, eggs\nbread\ntea, salt\n',
    ],
    [
      'the lines are next to each other',
      LIST,
      'milk, eggs\nbread\ntea\n',
      'milk\nbread, salt\ntea\n',
      'milk, eggs\nbread, salt\ntea\n',
    ],
    [
      'theirs has new lines above and below',
      LIST,
      'milk\nbread, eggs\ntea\n',
      'list\nmilk\nbread\ntea\nsalt\n',
      'list\nmilk\nbread, eggs\ntea\nsalt\n',
    ],
    [
      'the paragraphs are divided by empty lines',
      'milk\n\nbread\n\ntea\n',
      'milk\n\nbread, eggs\n\ntea\n',
      'milk\n\nbread\n\ntea\n\nsalt\n',
      'milk\n\nbread, eggs\n\ntea\n\nsalt\n',
    ],
    [
      'mine removes another line',
      LIST,
      'milk\ntea\n',
      'milk\nbread\ntea, salt\n',
      'milk\ntea, salt\n',
    ],
    [
      'theirs removes another line',
      LIST,
      'milk, eggs\nbread\ntea\n',
      'milk\nbread\n',
      'milk, eggs\nbread\n',
    ],
  ])('takes each change when %s', (_when, base, mine, theirs, merged) => {
    expect(mergeText(base, mine, theirs)).toBe(merged)
  })

  it('keeps both texts of a line changed on both sides, mine first', () => {
    expect(mergeText(LIST, 'milk, eggs\nbread\ntea\n', 'oat milk\nbread\ntea\n')).toBe(
      'milk, eggs\noat milk\nbread\ntea\n',
    )
  })

  it('keeps the lines both sides added at the same place', () => {
    expect(mergeText('milk\n', 'milk\neggs\n', 'milk\nbread\n')).toBe('milk\neggs\nbread\n')
  })

  it('keeps a change made the same on both sides once', () => {
    expect(mergeText(LIST, 'milk, eggs\nbread\ntea\n', 'milk, eggs\nbread\ntea, salt\n')).toBe(
      'milk, eggs\nbread\ntea, salt\n',
    )
  })

  it.each([
    ['mine', 'milk\ntea\n', 'milk\nbread, salt\ntea\n'],
    ['theirs', 'milk\nbread, salt\ntea\n', 'milk\ntea\n'],
  ])('keeps a changed line that %s removes', (_side, mine, theirs) => {
    expect(mergeText(LIST, mine, theirs)).toBe('milk\nbread, salt\ntea\n')
  })

  it('takes the change of each line when both sides change several lines', () => {
    expect(
      mergeText(LIST, 'milk, eggs\nbread, salt\ntea\n', 'milk\nbread, oats\ntea, mint\n'),
    ).toBe('milk, eggs\nbread, salt\nbread, oats\ntea, mint\n')
  })

  it('keeps the lines one side removed out of the text when the other side changed a line between them', () => {
    expect(mergeText(LIST, '', 'milk\nbread, salt\ntea\n')).toBe('bread, salt\n')
  })

  it('keeps a paragraph each side added at the end apart from the other', () => {
    expect(mergeText('milk\n', 'milk\n\neggs', 'milk\n\nbread\n')).toBe('milk\n\neggs\n\nbread\n')
  })

  it('counts a line break missing at the end of mine as no change', () => {
    expect(mergeText('milk\n', 'milk, eggs', 'milk\nbread\n')).toBe('milk, eggs\nbread\n')
  })

  it('adds the line break the core ends a text with', () => {
    expect(mergeText('milk', 'milk, eggs', 'milk\n')).toBe('milk, eggs\n')
  })

  it('joins changes at both ends of a long note', () => {
    const lines = Array.from({ length: 20_000 }, (_, index) => `item ${index}`)
    const change = (first: string, last: string): string =>
      [first, ...lines.slice(1, -1), last, ''].join('\n')

    const merged = mergeText(
      change('milk', 'tea'),
      change('milk, eggs', 'tea'),
      ['list', change('milk', 'tea'), 'salt', ''].join('\n'),
    )

    expect(merged).toBe(['list', change('milk, eggs', 'tea'), 'salt', ''].join('\n'))
  })
})
