import { Code, ConnectError } from '@connectrpc/connect'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import {
  formatErrorCodeMessage as formatErrorCode,
  formatErrorMessage as formatError,
  ReportedError,
} from '@numen/result'
import { t, type TextKey } from '../lib/t'

/** The sentences an error is shown as. Slices reach the error text through this file. */
export { formatError, formatErrorCode }

/** The clauses of the phone for a failed call whose error carries no message of its own. */
const CALL_CLAUSES: Readonly<Partial<Record<number, TextKey>>> = {
  [Code.DeadlineExceeded]: 'errors.timedOut',
  [Code.Unknown]: 'errors.notResponding',
  [Code.NotFound]: 'errors.notFound',
  [Code.Internal]: 'errors.internal',
}

/** The clauses of the phone for the error codes whose shared text does not fit under the title of a failed action. */
const CODE_CLAUSES: Readonly<Partial<Record<number, TextKey>>> = {
  [NOTE_ERROR_CODE.NOT_FOUND]: 'errors.notInVault',
  [NOTE_ERROR_CODE.CONFLICT]: 'errors.changedOutside',
  [NOTE_ERROR_CODE.CHANGED]: 'errors.changedOutside',
  [NOTE_ERROR_CODE.UNREADABLE]: 'errors.frontmatterUnreadable',
  [NOTE_ERROR_CODE.INVALID_NAME]: 'errors.invalidName',
  [NOTE_ERROR_CODE.INTERNAL]: 'errors.internal',
  [NOTE_ERROR_CODE.TIMEOUT]: 'errors.timedOut',
}

/** Why the call of an action failed, as a clause; empty when the call was canceled. */
export function formatCallClause(error: unknown): string {
  if (error instanceof ReportedError) return formatError(error)
  const key = CALL_CLAUSES[ConnectError.from(error).code]
  return key ? t(key) : formatError(error)
}

/** Why the core did not do an action, as a clause; empty when the action was canceled. */
export function formatCodeClause(errorCode: number): string {
  if (errorCode === NOTE_ERROR_CODE.CANCELED) return ''
  const key = CODE_CLAUSES[errorCode]
  return key ? t(key) : formatErrorCode(errorCode)
}
