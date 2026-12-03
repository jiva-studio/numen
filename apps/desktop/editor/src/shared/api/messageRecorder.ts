import type { LogPropertyValue } from '@numen/core-client'
import type { WindowLogClient } from './clients'

/** A warning or an error of the window as the application log keeps it. */
interface MessageRecord {
  readonly level: 'warning' | 'error'
  readonly source: 'window'
  readonly message: string
  readonly properties: Readonly<Record<string, LogPropertyValue>>
}

/** Writes a message of the window to the application log. */
export type MessageRecorder = (record: MessageRecord) => void

/** The recorder over the application log; a write that fails is dropped, as the log is where it would be reported. */
export const createMessageRecorder =
  (logs: Pick<WindowLogClient, 'writeLog'>): MessageRecorder =>
  (record) => {
    logs.writeLog(record).catch(() => undefined)
  }
