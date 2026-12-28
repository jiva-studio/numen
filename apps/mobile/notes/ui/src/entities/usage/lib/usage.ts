import { getDateLocale } from '@numen/ui'

/** The used part of the monthly allowance in whole percent, 100 once it is used up, and the RFC 3339 time it resets. */
export interface Usage {
  readonly percent: number
  readonly resetsAt: string
}

/** Whether the reset time of the usage is a time the phone can show the day of. */
export const hasResetDay = (usage: Usage): boolean => !Number.isNaN(Date.parse(usage.resetsAt))

/** The day the allowance resets, such as "13 January". */
export function getResetDay(usage: Usage): string {
  return new Intl.DateTimeFormat(getDateLocale(), { day: 'numeric', month: 'long' }).format(Date.parse(usage.resetsAt))
}
