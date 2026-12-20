import { describe, expect, it } from 'vitest'
import { getNeighbour, getScreenMotion } from './motion'

describe('how each screen moves', () => {
  it('shows the screen in force without motion before the row has moved', () => {
    expect(getScreenMotion(1, { current: 1, previous: 1, hasMoved: false })).toBe('shown')
    expect(getScreenMotion(0, { current: 1, previous: 1, hasMoved: false })).toBe('hidden-left')
    expect(getScreenMotion(2, { current: 1, previous: 1, hasMoved: false })).toBe('hidden-right')
  })

  it('brings a later screen in from the right and sends the earlier one out to the left', () => {
    const position = { current: 2, previous: 0, hasMoved: true }
    expect(getScreenMotion(2, position)).toBe('in-right')
    expect(getScreenMotion(0, position)).toBe('out-left')
    expect(getScreenMotion(1, position)).toBe('hidden-left')
  })

  it('brings an earlier screen in from the left and sends the later one out to the right', () => {
    const position = { current: 0, previous: 2, hasMoved: true }
    expect(getScreenMotion(0, position)).toBe('in-left')
    expect(getScreenMotion(2, position)).toBe('out-right')
    expect(getScreenMotion(1, position)).toBe('hidden-right')
  })

  it('brings the screen in force in from the left when it is also the screen before', () => {
    expect(getScreenMotion(1, { current: 1, previous: 1, hasMoved: true })).toBe('in-left')
  })
})

describe('the screen a swipe reaches', () => {
  it('is the neighbour on the side of the swipe', () => {
    expect(getNeighbour(1, 1, 3)).toBe(2)
    expect(getNeighbour(1, -1, 3)).toBe(0)
  })

  it('stays at an end of the row', () => {
    expect(getNeighbour(2, 1, 3)).toBe(2)
    expect(getNeighbour(0, -1, 3)).toBe(0)
    expect(getNeighbour(1, 0, 3)).toBe(1)
  })
})
