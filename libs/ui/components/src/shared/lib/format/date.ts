/**
 * The day of an instant such as "21 December", with the year after it when the year is not the one of `now`, in UTC. An
 * instant that is not a date gives an empty text.
 */
export function formatDay(instant: string, now: number, locale: string): string {
  const date = new Date(instant)
  if (Number.isNaN(date.getTime())) return ''
  const isThisYear = date.getUTCFullYear() === new Date(now).getUTCFullYear()
  return new Intl.DateTimeFormat(locale, {
    day: 'numeric',
    month: 'long',
    ...(isThisYear ? {} : { year: 'numeric' }),
    timeZone: 'UTC',
  }).format(date)
}
