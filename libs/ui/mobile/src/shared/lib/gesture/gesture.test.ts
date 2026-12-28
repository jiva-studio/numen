import { describe, expect, it } from 'vitest'
import { getSwipeStep, isDismissDrag, isDismissSwipe } from '.'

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

describe('a card that follows a finger', () => {
  it('goes away past the distance, or after a short flick down', () => {
    expect(isDismissDrag(25, 0)).toBe(true)
    expect(isDismissDrag(7, 0.6)).toBe(true)
  })

  it('stays for a short or tiny move, and when the finger goes back up', () => {
    expect(isDismissDrag(24, 0.5)).toBe(false)
    expect(isDismissDrag(6, 2)).toBe(false)
    expect(isDismissDrag(80, -0.6)).toBe(false)
  })
})
