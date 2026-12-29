import { describe, expect, it } from 'vitest'
import { formatFileDate } from './fileDate'

const at = (year: number, month: number, day: number, hour = 12, minute = 0) =>
  new Date(year, month - 1, day, hour, minute).getTime()

const NOW = at(2026, 12, 29, 18)

describe('formatFileDate', () => {
  it('gives the time of a file changed today', () => {
    expect(formatFileDate(at(2026, 12, 29, 9, 5), NOW, 'en-GB')).toBe('09:05')
  })

  it('gives the day of a file changed earlier this year', () => {
    expect(formatFileDate(at(2026, 12, 28, 23, 59), NOW, 'en-GB')).toBe('28 December')
  })

  it('adds the year to a day of another year', () => {
    expect(formatFileDate(at(2025, 3, 4), NOW, 'en-GB')).toBe('4 March 2025')
  })
})
