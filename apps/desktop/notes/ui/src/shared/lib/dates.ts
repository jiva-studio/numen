/** The date of an instant as a person reads it, in UTC, or an empty text where the instant is not a date. */
export function formatLongDate(instant: string, locale: string): string {
  const date = new Date(instant)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat(locale, { dateStyle: 'long', timeZone: 'UTC' }).format(date)
}
