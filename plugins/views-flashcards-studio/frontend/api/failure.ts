/**
 * The failure of an API method, and the sentence it is reported as.
 */
import { formatErrorMessage } from '@numen/plugin-sdk'
import type { ApiError } from '@numen/plugin-sdk'
import { getErrorText, t } from '../lib/t'

/** A method that failed: the code of the API error, and the message the backend gave with its params. */
export class ApiFailure extends Error {
  readonly code: string
  readonly params?: Readonly<Record<string, string>>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'ApiFailure'
    this.code = error.code
    if (error.params) this.params = error.params
  }
}

/** The failure of a call that the window itself stopped. */
export const CANCELED: ApiError = { code: 'canceled', message: 'canceled' }

/** The codes whose message is written for the user who is waiting. */
const MESSAGE_CODES: ReadonlySet<string> = new Set([
  'invalid_argument',
  'failed_precondition',
  'unavailable',
])

/** The text for each code when its message is not written for the user. */
const CODE_TEXTS: Readonly<Record<string, Parameters<typeof t>[0]>> = {
  invalid_argument: 'error.invalidRequest',
  not_found: 'error.missing',
  failed_precondition: 'error.notPossible',
  unavailable: 'error.busy',
}

/** The words of a caught failure; the SDK words any failure that is not an API failure. */
export const formatFailureMessage = (error: unknown): string => {
  if (!(error instanceof ApiFailure)) return formatErrorMessage(error)
  if (error.code === CANCELED.code) return ''
  const message = getErrorText(error).trim()
  if (MESSAGE_CODES.has(error.code) && message) return message
  return t(CODE_TEXTS[error.code] ?? 'error.internal')
}
