import { describe, expect, it } from 'vitest'
import { findTextChanges, type TextChange } from './textChanges'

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

describe('a character of two code units', () => {
  it('is not cut in a line that changes in several places', () => {
    expect(findTextChanges('a\u{1F600}b\nmilk\nx', 'a\u{1F601}b\nmilk\ny')).toStrictEqual([
      { start: 1, end: 3, text: '\u{1F601}' },
      { start: 10, end: 11, text: 'y' },
    ])
  })
})
