/**
 * How the times of a running plugin are written for a person: a duration in its two largest units,
 * and the count of running plugins.
 */
import { t } from './t'

/** The mark in front of the count in the title bar. */
export const MARK = '◈'

export const NO_VALUE = '–'

const SECOND = 1_000
const MINUTE = 60 * SECOND
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

const pad = (value: number) => String(value).padStart(2, '0')

/**
 * A duration in its two largest units, the second one padded: `45s`, `12m 05s`, `3h 07m`, `2d 04h`.
 * A negative duration is written as zero.
 */
export function formatDuration(ms: number): string {
  const total = Math.max(0, Math.floor(ms / SECOND)) * SECOND
  const seconds = Math.floor((total % MINUTE) / SECOND)
  const minutes = Math.floor((total % HOUR) / MINUTE)
  const hours = Math.floor((total % DAY) / HOUR)
  if (total < MINUTE) return t('duration.seconds', { seconds })
  if (total < HOUR) return t('duration.minutes', { minutes, seconds: pad(seconds) })
  if (total < DAY) return t('duration.hours', { hours, minutes: pad(minutes) })
  return t('duration.days', { days: Math.floor(total / DAY), hours: pad(hours) })
}

/** A whole number with the thousands separator of the locale; the locale of the window when none. */
export function formatCount(value: number, locale?: string): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 0 }).format(value)
}

/** The tooltip and the accessible name of the title bar item: how many plugins run. */
export function formatSummary(count: number, locale?: string): string {
  if (count === 0) return t('plugins.none')
  return t('plugins.count', { count, shown: formatCount(count, locale) })
}
