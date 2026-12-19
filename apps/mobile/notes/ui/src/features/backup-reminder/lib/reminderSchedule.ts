/**
 * When the closed reminder to back up the identity is shown again: 1, 3, 7 and 14 days after its first four closes,
 * then 30 days after each later one.
 */
const DAY_MS = 24 * 60 * 60 * 1000
const FIRST_WAITS_DAYS = [1, 3, 7, 14] as const
const LATER_WAIT_DAYS = 30

/** How often the person closed the reminder, and when they closed it last, in milliseconds since the epoch. */
export interface ReminderClosing {
  readonly count: number
  readonly closedAt: number
}

/** Whether the reminder is shown at `now`: always when it was never closed. */
export function isReminderDue(closing: ReminderClosing | undefined, now: number): boolean {
  if (closing === undefined) return true
  const waitDays = FIRST_WAITS_DAYS[closing.count - 1] ?? LATER_WAIT_DAYS
  return now - closing.closedAt >= waitDays * DAY_MS
}

/** The closing kept in `text`, or undefined when the text holds none. */
export function readReminderClosing(text: string | null): ReminderClosing | undefined {
  if (text === null || text === '') return undefined
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch {
    return undefined
  }
  if (typeof parsed !== 'object' || parsed === null) return undefined
  const { count, closedAt } = parsed as Partial<Record<keyof ReminderClosing, unknown>>
  if (typeof count !== 'number' || typeof closedAt !== 'number' || count < 1) return undefined
  return { count, closedAt }
}

export const writeReminderClosing = (closing: ReminderClosing): string => JSON.stringify(closing)
