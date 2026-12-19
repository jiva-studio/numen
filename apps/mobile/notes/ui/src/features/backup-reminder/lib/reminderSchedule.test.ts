/** When the closed reminder to back up the identity is shown again: after 1, 3, 7 and 14 days, then every 30 days. */
import { describe, expect, it } from 'vitest'
import { isReminderDue, readReminderClosing, writeReminderClosing } from './reminderSchedule'

const DAY_MS = 24 * 60 * 60 * 1000
const CLOSED_AT = Date.UTC(2026, 11, 19, 9, 0)

describe('isReminderDue', () => {
  it('shows a reminder that was never closed', () => {
    expect(isReminderDue(undefined, CLOSED_AT)).toBe(true)
  })

  it.each([
    [1, 1],
    [2, 3],
    [3, 7],
    [4, 14],
    [5, 30],
    [9, 30],
  ])('after the close number %i, shows the reminder again after %i days and not before', (count, days) => {
    const closing = { count, closedAt: CLOSED_AT }

    expect(isReminderDue(closing, CLOSED_AT + days * DAY_MS - 1)).toBe(false)
    expect(isReminderDue(closing, CLOSED_AT + days * DAY_MS)).toBe(true)
  })
})

describe('readReminderClosing', () => {
  it('reads back the closing it wrote', () => {
    const closing = { count: 3, closedAt: CLOSED_AT }

    expect(readReminderClosing(writeReminderClosing(closing))).toStrictEqual(closing)
  })

  it.each([null, '', 'closed', '{"count":"3","closedAt":0}', '{"count":0,"closedAt":0}'])(
    'reads no closing from %j',
    (text) => {
      expect(readReminderClosing(text)).toBeUndefined()
    },
  )
})
