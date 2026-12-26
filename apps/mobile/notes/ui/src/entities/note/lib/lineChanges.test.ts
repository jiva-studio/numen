import { describe, expect, it } from 'vitest'
import { findLineChanges } from './lineChanges'

describe('findLineChanges', () => {
  it('finds each run of lines that differs', () => {
    expect(
      findLineChanges(['milk', 'bread', 'tea', 'salt'], ['eggs', 'milk', 'bread', 'oats', 'salt']),
    ).toStrictEqual([
      { start: 0, end: 0, lines: ['eggs'] },
      { start: 2, end: 3, lines: ['oats'] },
    ])
  })

  it('finds nothing in equal texts', () => {
    expect(findLineChanges(['milk'], ['milk'])).toStrictEqual([])
  })

  it('takes a long text with most lines different as one change', () => {
    const createLines = (word: string) =>
      Array.from({ length: 5_000 }, (_, index) => (index % 2 ? 'tea' : `${word} ${index}`))

    expect(findLineChanges(createLines('milk'), createLines('bread'))).toStrictEqual([
      { start: 0, end: 4_999, lines: createLines('bread').slice(0, -1) },
    ])
  })
})
