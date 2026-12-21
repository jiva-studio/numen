import { describe, expect, it } from 'vitest'
import { getTooltipPosition, POINTER_CLEARANCE } from './placement'

const room = { width: 1000, height: 800 }
const size = { width: 200, height: 60 }
const margin = 8
const gap = 8

describe('the place of a tooltip', () => {
  it('starts below the tip of the pointer, at its x', () => {
    expect(getTooltipPosition({ at: { x: 300, y: 200 }, size, room, margin, gap })).toEqual({
      x: 300,
      y: 200 + POINTER_CLEARANCE,
    })
  })

  it('moves left to stay inside the right edge of the window', () => {
    expect(getTooltipPosition({ at: { x: 950, y: 200 }, size, room, margin, gap }).x).toBe(
      1000 - 200 - margin,
    )
  })

  it('goes above the pointer where the bottom has no free space', () => {
    expect(getTooltipPosition({ at: { x: 300, y: 780 }, size, room, margin, gap }).y).toBe(
      780 - gap - 60,
    )
  })

  it('stays below the pointer where neither side has free space', () => {
    const tall = { width: 200, height: 790 }

    expect(getTooltipPosition({ at: { x: 300, y: 20 }, size: tall, room, margin, gap }).y).toBe(
      margin,
    )
  })

  it('is centred under a focused element', () => {
    const at = { x: 400, y: 200, width: 20, height: 20 }

    expect(getTooltipPosition({ at, size, room, margin, gap })).toEqual({ x: 310, y: 228 })
  })

  it('goes above a focused element at the bottom of the window', () => {
    const at = { x: 400, y: 760, width: 20, height: 20 }

    expect(getTooltipPosition({ at, size, room, margin, gap }).y).toBe(760 - gap - 60)
  })
})
