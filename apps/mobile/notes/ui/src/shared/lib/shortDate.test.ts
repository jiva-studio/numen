import { describe, expect, it } from 'vitest'
import { createShortDateFormats, formatShortDate } from './shortDate'

const at = (year: number, month: number, day: number, hour = 12, minute = 0) =>
  new Date(year, month - 1, day, hour, minute).getTime()

const NOW = at(2026, 12, 29, 18)
const FORMATS = createShortDateFormats('en-GB')

describe('formatShortDate', () => {
  it('gives the time of a file changed today', () => {
    expect(formatShortDate(at(2026, 12, 29, 9, 5), NOW, FORMATS)).toBe('09:05')
  })

  it('gives the day of a file changed earlier this year', () => {
    expect(formatShortDate(at(2026, 12, 28, 23, 59), NOW, FORMATS)).toBe('28 December')
  })

  it('gives the day of a file changed on this day of an earlier month', () => {
    expect(formatShortDate(at(2026, 11, 29, 18), NOW, FORMATS)).toBe('29 November')
  })

  it('adds the year to a day of another year', () => {
    expect(formatShortDate(at(2025, 3, 4), NOW, FORMATS)).toBe('4 March 2025')
  })
})
