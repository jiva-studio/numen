import { Code, ConnectError } from '@connectrpc/connect'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import {
  formatErrorCodeMessage as formatErrorCode,
  formatErrorMessage as formatError,
  ReportedError,
} from '@numen/result'

/** The sentences an error is shown as. Slices reach the error text through this file. */
export { formatError, formatErrorCode }

const CHANGED_OUTSIDE = 'it was changed outside Numen'
const TIMED_OUT = 'the request timed out'
const INTERNAL_ERROR = 'Numen had an internal error'

/** The clauses of the phone for a failed call whose error carries no message of its own. */
const CALL_CLAUSES: Readonly<Partial<Record<number, string>>> = {
  [Code.DeadlineExceeded]: TIMED_OUT,
  [Code.Unknown]: 'Numen is not responding',
  [Code.NotFound]: 'it was not found',
  [Code.Internal]: INTERNAL_ERROR,
}

/** The clauses of the phone for the error codes whose shared text does not fit under the title of a failed action. */
const CODE_CLAUSES: Readonly<Partial<Record<number, string>>> = {
  [NOTE_ERROR_CODE.NOT_FOUND]: 'it is not in the vault',
  [NOTE_ERROR_CODE.CONFLICT]: CHANGED_OUTSIDE,
  [NOTE_ERROR_CODE.CHANGED]: CHANGED_OUTSIDE,
  [NOTE_ERROR_CODE.UNREADABLE]: 'its frontmatter cannot be read',
  [NOTE_ERROR_CODE.INVALID_NAME]: 'the name is not allowed',
  [NOTE_ERROR_CODE.INTERNAL]: INTERNAL_ERROR,
  [NOTE_ERROR_CODE.TIMEOUT]: TIMED_OUT,
  [NOTE_ERROR_CODE.CANCELED]: '',
}

/** Why the call of an action failed, as a clause; empty when the call was canceled. */
export function formatCallClause(error: unknown): string {
  if (error instanceof ReportedError) return formatError(error)
  return CALL_CLAUSES[ConnectError.from(error).code] ?? formatError(error)
}

/** Why the core did not do an action, as a clause; empty when the action was canceled. */
export const formatCodeClause = (errorCode: number): string =>
  CODE_CLAUSES[errorCode] ?? formatErrorCode(errorCode)
