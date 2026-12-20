import { describe, expect, it } from 'vitest'
import {
  getSlide,
  getSlideOpacity,
  getSlideShift,
  getSwipeStep,
  isCancelNear,
  isCancelReached,
  isDismissSwipe,
} from '.'

describe('a swipe across a row of screens', () => {
  it('goes to the next screen when the finger moves left far enough', () => {
    expect(getSwipeStep(-80, 10)).toBe(1)
  })

  it('goes to the screen before when the finger moves right far enough', () => {
    expect(getSwipeStep(80, -10)).toBe(-1)
  })

  it('goes nowhere when the finger moves too little', () => {
    expect(getSwipeStep(-69, 0)).toBe(0)
  })

  it('goes to the next screen when the finger moves exactly the swipe distance', () => {
    expect(getSwipeStep(-70, 0)).toBe(1)
  })

  it('goes nowhere when the finger moves more down than across', () => {
    expect(getSwipeStep(-80, 90)).toBe(0)
  })

  it('goes across when the finger moves as far down as across', () => {
    expect(getSwipeStep(-80, 80)).toBe(1)
  })
})

describe('a swipe down a card', () => {
  it('puts the card away past the distance', () => {
    expect(isDismissSwipe(25)).toBe(true)
  })

  it('leaves the card for a short or upward move', () => {
    expect(isDismissSwipe(24)).toBe(false)
    expect(isDismissSwipe(-40)).toBe(false)
  })
})

describe('the slide of a hold', () => {
  it('counts only a slide to the left', () => {
    expect(getSlide(200, 260)).toBe(0)
    expect(getSlide(200, 150)).toBe(-50)
  })

  it('marks the cancel warning before the cancel distance', () => {
    expect(isCancelNear(-91)).toBe(true)
    expect(isCancelNear(-90)).toBe(false)
    expect(isCancelNear(-50)).toBe(false)
    expect(isCancelReached(-91)).toBe(false)
    expect(isCancelReached(-120)).toBe(false)
    expect(isCancelReached(-121)).toBe(true)
  })

  it('shifts the field by half the slide and fades it to an opacity of 0.3 at least', () => {
    expect(getSlideShift(-50)).toBe(-25)
    expect(getSlideOpacity(0)).toBe(1)
    expect(getSlideOpacity(-100)).toBe(0.5)
    expect(getSlideOpacity(-400)).toBe(0.3)
  })
})
