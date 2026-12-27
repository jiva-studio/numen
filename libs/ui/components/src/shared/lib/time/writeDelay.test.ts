import { describe, expect, it } from 'vitest'
import { getWriteDelay } from './writeDelay'

describe('the delay of a write of typed text', () => {
  it('is a pause after an edit', () => {
    expect(getWriteDelay(1000, 1000)).toBe(800)
    expect(getWriteDelay(1000, 5200)).toBe(800)
  })

  it('ends five seconds after the oldest unwritten edit', () => {
    expect(getWriteDelay(1000, 5500)).toBe(500)
    expect(getWriteDelay(1000, 6000)).toBe(0)
  })

  it('is never negative', () => {
    expect(getWriteDelay(1000, 9000)).toBe(0)
  })
})
