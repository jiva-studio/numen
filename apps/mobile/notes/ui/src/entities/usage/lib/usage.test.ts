import { describe, expect, it } from 'vitest'
import { getResetDay, hasResetDay } from './usage'

describe('hasResetDay', () => {
  it.each([
    ['2027-01-13T12:00:00Z', true],
    ['', false],
    ['soon', false],
  ])('for %o is %o', (resetsAt, expected) => {
    expect(hasResetDay({ percent: 50, resetsAt })).toBe(expected)
  })
})

describe('getResetDay', () => {
  it('names the day and the month', () => {
    expect(getResetDay({ percent: 50, resetsAt: '2027-01-13T12:00:00Z' })).toBe('13 January')
  })
})
