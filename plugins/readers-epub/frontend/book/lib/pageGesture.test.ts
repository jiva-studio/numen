import { describe, expect, it } from 'vitest'
import { pressPage, swipePage } from './pageGesture'
import { EDGE, SWIPE } from './pageGestureSizes'

const WIDE = 800

describe('swipePage and pressPage', () => {
  it('maps swipe leftward to next page and swipe rightward to previous page', () => {
    expect(swipePage(-SWIPE)).toBe('next')
    expect(swipePage(SWIPE)).toBe('back')
  })

  it('ignores swipe when displacement is below threshold', () => {
    expect(swipePage(0)).toBeUndefined()
    expect(swipePage(SWIPE - 1)).toBeUndefined()
    expect(swipePage(1 - SWIPE)).toBeUndefined()
  })

  it('maps edge presses to page turns', () => {
    expect(pressPage(0, WIDE)).toBe('back')
    expect(pressPage(WIDE * EDGE, WIDE)).toBe('back')
    expect(pressPage(WIDE, WIDE)).toBe('next')
    expect(pressPage(WIDE * (1 - EDGE), WIDE)).toBe('next')
  })

  it('ignores presses in the central area', () => {
    expect(pressPage(WIDE / 2, WIDE)).toBeUndefined()
    expect(pressPage(10, 0)).toBeUndefined()
  })
})
