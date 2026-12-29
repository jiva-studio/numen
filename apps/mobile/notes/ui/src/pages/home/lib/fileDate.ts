/**
 * When a file was changed, as short as it can be said: the time for one changed on the day of `now`, else the day, with
 * the year when it is not the one of `now`. In the time zone of the phone.
 */
export function formatFileDate(modifiedUnixMs: number, now: number, locale: string): string {
  const date = new Date(modifiedUnixMs)
  const today = new Date(now)
  if (date.toDateString() === today.toDateString()) {
    return new Intl.DateTimeFormat(locale, { timeStyle: 'short' }).format(date)
  }
  const isThisYear = date.getFullYear() === today.getFullYear()
  return new Intl.DateTimeFormat(locale, {
    day: 'numeric',
    month: 'long',
    ...(isThisYear ? {} : { year: 'numeric' }),
  }).format(date)
}
