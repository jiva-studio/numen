/** The formats of a short date in one language, made once for all rows of a list. */
export interface ShortDateFormats {
  readonly time: Intl.DateTimeFormat
  readonly day: Intl.DateTimeFormat
  readonly dayWithYear: Intl.DateTimeFormat
}

export function createShortDateFormats(locale: string): ShortDateFormats {
  return {
    time: new Intl.DateTimeFormat(locale, { timeStyle: 'short' }),
    day: new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'long' }),
    dayWithYear: new Intl.DateTimeFormat(locale, {
      day: 'numeric',
      month: 'long',
      year: 'numeric',
    }),
  }
}

/**
 * A moment as short as possible: the time for one on the day of `now`, else the day, with the
 * year when it is not the one of `now`. In the time zone of the phone.
 */
export function formatShortDate(
  unixMs: number,
  now: number,
  formats: ShortDateFormats,
): string {
  const date = new Date(unixMs)
  const today = new Date(now)
  if (date.toDateString() === today.toDateString()) return formats.time.format(date)
  const isThisYear = date.getFullYear() === today.getFullYear()
  return (isThisYear ? formats.day : formats.dayWithYear).format(date)
}

/**
 * A moment with its time in the fewest words: the time for one on the day of `now`, the day and the time for another
 * day of the year, and the date alone for an earlier year. In the time zone of the phone.
 */
export function formatShortMoment(unixMs: number, now: number, locale: string): string {
  const date = new Date(unixMs)
  const today = new Date(now)
  const time = { hour: '2-digit', minute: '2-digit' } as const
  const isThisYear = date.getFullYear() === today.getFullYear()
  const day = isThisYear ? ({ day: 'numeric', month: 'short', ...time } as const) : ({ dateStyle: 'short' } as const)
  const isToday = date.toDateString() === today.toDateString()
  return new Intl.DateTimeFormat(locale, isToday ? time : day).format(date)
}
