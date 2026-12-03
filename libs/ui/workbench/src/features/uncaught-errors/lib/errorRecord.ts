/** An uncaught error of the window as the application log keeps it. */
export interface ErrorRecord {
  readonly level: 'error'
  readonly source: 'window'
  readonly message: string
  readonly properties: Readonly<Record<string, string>>
}

/** Where an error was raised inside the window, beyond the error itself. */
export type ErrorPlace = Readonly<Record<string, string>>

/** The record of `error`: its message, and its name and stack when it is an `Error`. */
export function createErrorRecord(error: unknown, place: ErrorPlace = {}): ErrorRecord {
  if (!(error instanceof Error)) {
    return { level: 'error', source: 'window', message: String(error), properties: place }
  }
  return {
    level: 'error',
    source: 'window',
    message: error.message,
    properties: { name: error.name, stack: error.stack ?? '', ...place },
  }
}
