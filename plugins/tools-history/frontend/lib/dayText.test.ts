import { afterEach, describe, expect, it, vi } from 'vitest'
import { formatDay } from './dayText'

afterEach(() => {
  vi.unstubAllEnvs()
})

describe('the name of a day', () => {
  it('is Yesterday for the day before one that starts without a midnight', () => {
    vi.stubEnv('TZ', 'America/Havana')
    const now = new Date(2027, 2, 14, 12, 0).getTime()
    const start = new Date(2027, 2, 13).setHours(0, 0, 0, 0)

    expect(formatDay(start, now, 'en')).toBe('Yesterday')
  })
})
