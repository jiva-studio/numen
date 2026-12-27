/** What the stories of the Logs tab share: an entry, the log it comes from and the closed rows drawn. */
import { within } from 'storybook/test'
import type { LogEntry, LogHost, LogLevel } from '@numen/plugin-sdk'

const AT = Date.UTC(2026, 3, 14, 9, 12, 4, 120)

export const entry = (
  seconds: number,
  level: LogLevel,
  source: string,
  message: string,
  properties: Readonly<Record<string, string>> = {},
): LogEntry => ({ time: AT + seconds * 1_000, level, source, message, properties })

export const createLogHost = (entries: readonly LogEntry[]): LogHost => ({
  getLevel: async () => 'debug',
  setLevel: async () => undefined,
  watch: (handler) => {
    handler(entries)
    return { dispose: () => undefined }
  },
  write: async () => undefined,
})

export const getRows = (canvasElement: HTMLElement) =>
  within(canvasElement).getAllByRole('button', { expanded: false })
