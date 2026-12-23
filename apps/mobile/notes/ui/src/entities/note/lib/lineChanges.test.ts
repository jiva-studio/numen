import { describe, expect, it } from 'vitest'
import { findLineChanges, findTextChanges, type TextChange } from './lineChanges'

const applyChanges = (text: string, changes: readonly TextChange[]): string =>
  changes.reduceRight(
    (current, change) => current.slice(0, change.start) + change.text + current.slice(change.end),
    text,
  )

function listTexts(length: number): string[] {
  if (length === 0) return ['']
  const shorter = listTexts(length - 1)
  return [...new Set(shorter.flatMap((text) => [text, `a\n${text}`, `b\n${text}`, `\n${text}`]))]
}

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

describe('findTextChanges', () => {
  it('cuts a change down to the characters that differ', () => {
    expect(findTextChanges('milk\nbread\ntea', 'milk\nbrown bread\ntea, salt')).toStrictEqual([
      { start: 7, end: 7, text: 'own br' },
      { start: 14, end: 14, text: ', salt' },
    ])
  })

  it('makes the second text out of the first for every pair of short texts', () => {
    const texts = [...listTexts(3), 'a', 'a\nb', '\n\na']

    for (const text of texts) {
      for (const next of texts) expect(applyChanges(text, findTextChanges(text, next))).toBe(next)
    }
  })
})
