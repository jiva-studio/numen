/** The formats of the date of a file in one language, made once for all rows of a list. */
export interface FileDateFormats {
  readonly time: Intl.DateTimeFormat
  readonly day: Intl.DateTimeFormat
  readonly dayWithYear: Intl.DateTimeFormat
}

export function createFileDateFormats(locale: string): FileDateFormats {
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
 * When a file was changed, as short as possible: the time for one changed on the day of `now`, else the day, with the
 * year when it is not the one of `now`. In the time zone of the phone.
 */
export function formatFileDate(
  modifiedUnixMs: number,
  now: number,
  formats: FileDateFormats,
): string {
  const date = new Date(modifiedUnixMs)
  const today = new Date(now)
  if (date.toDateString() === today.toDateString()) return formats.time.format(date)
  const isThisYear = date.getFullYear() === today.getFullYear()
  return (isThisYear ? formats.day : formats.dayWithYear).format(date)
}
