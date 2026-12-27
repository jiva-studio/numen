import { describe, expect, it } from 'vitest'
import type { PageNavigationAction } from '@numen/ui'
import { SWIPE } from './pageGestureSizes'
import { dragPage, goToPage } from './pageStep'

const WIDE = 800

describe('dragPage', () => {
  const turn = (from: number, to: number, hasSelection = false) =>
    dragPage(from, to, { wide: WIDE, hasSelection })

  it('determines page turn direction from swipe gesture', () => {
    expect(turn(500, 500 - SWIPE)).toBe('next')
    expect(turn(500, 500 + SWIPE)).toBe('back')
  })

  it('triggers page turn on static tap near edges', () => {
    expect(turn(10, 10)).toBe('back')
    expect(turn(WIDE - 10, WIDE - 10)).toBe('next')
  })

  it('ignores gestures when text selection is active', () => {
    expect(turn(500, 500 - SWIPE, true)).toBeUndefined()
    expect(turn(WIDE - 10, WIDE - 10, true)).toBeUndefined()
    expect(turn(10, 10, true)).toBeUndefined()
  })
})

describe('goToPage', () => {
  const span = { start: 400, end: 900 }
  const book = { start: 0, end: 1400 }
  const to = (way: PageNavigationAction, spread: number, count: number, s = span, b = book) =>
    goToPage(way, { spread, count, span: s, book: b })

  it('navigates to target spread within document boundaries', () => {
    expect(to('next', 0, 3)).toStrictEqual({ spread: 1 })
    expect(to('back', 2, 3)).toStrictEqual({ spread: 1 })
    expect(to('first', 1, 3)).toStrictEqual({ spread: 0 })
    expect(to('first', 2, 3)).toStrictEqual({ spread: 0 })
    expect(to('last', 1, 3)).toStrictEqual({ spread: 2 })
  })

  it('transitions to adjacent document offsets at boundary edges', () => {
    expect(to('next', 2, 3)).toStrictEqual({ offset: 900 })
    expect(to('back', 0, 3)).toStrictEqual({ offset: 399 })
    expect(to('back', 1, 3)).toStrictEqual({ spread: 0 })
    expect(to('back', 0, 3, span, { start: 399, end: 1400 })).toStrictEqual({ offset: 399 })
  })

  it('returns empty result at start or end of book', () => {
    expect(to('next', 2, 3, span, span)).toStrictEqual({})
    expect(to('back', 0, 3, span, span)).toStrictEqual({})
  })
})
