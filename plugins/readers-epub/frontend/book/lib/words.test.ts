import { describe, expect, it } from 'vitest'
import { BOOK_WORDS } from './words'

describe('BOOK_WORDS', () => {
  it('formats active page against total pages', () => {
    expect(BOOK_WORDS.of(3, 40)).toBe('3 of 40')
  })

  it('formats remaining pages count in singular and plural forms', () => {
    expect(BOOK_WORDS.left(1)).toBe('1 page left in chapter')
    expect(BOOK_WORDS.left(5)).toBe('5 pages left in chapter')
  })
})
