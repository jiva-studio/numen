import { describe, expect, it } from 'vitest'
import { formatDay } from './date'

const NOW = Date.parse('2026-12-22T09:00:00Z')

describe('a day', () => {
  it('is read as the day and the month in the current year', () => {
    expect(formatDay('2026-12-21T18:00:00Z', NOW)).toBe('21 December')
  })

  it('has its year in another year', () => {
    expect(formatDay('2025-03-04T10:00:00Z', NOW)).toBe('4 March 2025')
  })

  it('is the day in UTC', () => {
    expect(formatDay('2026-12-05T23:30:00-05:00', NOW)).toBe('6 December')
  })

  it('is empty where the instant is not a date', () => {
    expect(formatDay('', NOW)).toBe('')
  })
})
