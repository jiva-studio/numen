const DAY_MONTH = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'long',
  timeZone: 'UTC',
})
const DAY_MONTH_YEAR = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
  timeZone: 'UTC',
})

/**
 * The day of an instant as "21 December", with the year after it when the year is not the one of `now`, in UTC. An
 * instant that is not a date gives an empty text.
 */
export function formatDay(instant: string, now: number): string {
  const date = new Date(instant)
  if (Number.isNaN(date.getTime())) return ''
  const isThisYear = date.getUTCFullYear() === new Date(now).getUTCFullYear()
  return (isThisYear ? DAY_MONTH : DAY_MONTH_YEAR).format(date)
}
