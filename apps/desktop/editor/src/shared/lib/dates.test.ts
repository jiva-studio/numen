import { describe, expect, it } from 'vitest'
import { formatLongDate } from './dates'

describe('the long date of an instant', () => {
  it('spells the month in the locale it is given', () => {
    expect(formatLongDate('2026-12-05T10:00:00Z', 'en')).toBe('December 5, 2026')
  })

  it('reads the day in UTC whatever the zone of the instant says', () => {
    expect(formatLongDate('2026-12-05T23:30:00-05:00', 'en')).toBe('December 6, 2026')
  })

  it('is empty for text that is not a date', () => {
    expect(formatLongDate('not a date', 'en')).toBe('')
  })
})
