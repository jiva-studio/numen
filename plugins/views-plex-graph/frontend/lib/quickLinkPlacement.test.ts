import { describe, expect, it } from 'vitest'
import { getShiftIntoArea, getVisibleArea } from './quickLinkPlacement'

describe('getVisibleArea', () => {
  const container = { left: 10, top: 20, width: 400, height: 800 }

  it('is the container when the viewport shows all of it', () => {
    const viewport = { left: 0, top: 0, width: 1000, height: 1000 }
    expect(getVisibleArea({ container, viewport, footRoom: 0 })).toEqual(container)
  })

  it('ends at the edges of a smaller viewport', () => {
    const viewport = { left: 50, top: 100, width: 200, height: 300 }
    expect(getVisibleArea({ container, viewport, footRoom: 0 })).toEqual(viewport)
  })

  it('ends above the foot room of the container', () => {
    const viewport = { left: 0, top: 0, width: 1000, height: 1000 }
    expect(getVisibleArea({ container, viewport, footRoom: 90 }).height).toBe(710)
  })

  it('ends above the foot room of a viewport that covers the foot of the container', () => {
    const viewport = { left: 0, top: 0, width: 1000, height: 500 }
    expect(getVisibleArea({ container, viewport, footRoom: 90 }).height).toBe(390)
  })

  it('has no size when the viewport shows nothing of the container', () => {
    const viewport = { left: 500, top: 900, width: 100, height: 100 }
    expect(getVisibleArea({ container, viewport, footRoom: 0 })).toMatchObject({
      width: 0,
      height: 0,
    })
  })
})

describe('getShiftIntoArea', () => {
  const area = { left: 0, top: 50, width: 400, height: 300 }

  it('is zero for a frame inside the area, its edges included', () => {
    expect(getShiftIntoArea({ left: 0, top: 50, width: 400, height: 300 }, area)).toEqual({
      x: 0,
      y: 0,
    })
  })

  it('brings a frame past the right and bottom edges back to them', () => {
    expect(getShiftIntoArea({ left: 250, top: 330, width: 200, height: 40 }, area)).toEqual({
      x: -50,
      y: -20,
    })
  })

  it('brings a frame past the left and top edges back to them', () => {
    expect(getShiftIntoArea({ left: -30, top: 40, width: 200, height: 40 }, area)).toEqual({
      x: 30,
      y: 10,
    })
  })

  it('puts a frame larger than the area at its left and top edges', () => {
    expect(getShiftIntoArea({ left: 20, top: 80, width: 500, height: 400 }, area)).toEqual({
      x: -20,
      y: -30,
    })
  })
})
