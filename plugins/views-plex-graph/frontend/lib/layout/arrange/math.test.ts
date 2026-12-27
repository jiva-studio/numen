/** The fractions the motion is worked in. */
import { describe, expect, it } from 'vitest'
import { clampToUnit, computeEaseOut } from './math'

describe('clamping to the unit range', () => {
  it('keeps a fraction as it is', () => {
    expect(clampToUnit(0.4)).toBe(0.4)
  })

  it('holds a number outside the range to its nearest end', () => {
    expect(clampToUnit(-3)).toBe(0)
    expect(clampToUnit(7)).toBe(1)
  })

  it('reads not a number as all the way through', () => {
    expect(clampToUnit(Number.NaN)).toBe(1)
  })
})

describe('the easing', () => {
  it('starts and ends where it should', () => {
    expect(computeEaseOut(0)).toBe(0)
    expect(computeEaseOut(1)).toBe(1)
  })

  it('covers most of the distance early, so the end is the slow part', () => {
    expect(computeEaseOut(0.5)).toBeGreaterThan(0.75)
    expect(computeEaseOut(0.9)).toBeGreaterThan(0.99)
  })

  it('never goes backwards', () => {
    for (let t = 0; t < 1; t += 0.05) {
      expect(computeEaseOut(t + 0.05)).toBeGreaterThanOrEqual(computeEaseOut(t))
    }
  })
})
