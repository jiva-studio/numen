import { Code, ConnectError } from '@connectrpc/connect'
import { NOTE_ERROR_CODE, type ConnectionCallFailure } from '@numen/core-client'
import {
  formatErrorCodeMessage as formatErrorCode,
  formatErrorMessage,
  ReportedError,
} from '@numen/result'
import { t, type TextKey } from '../lib/t'

/** The sentences an error is shown as. Slices reach the error text through this file. */
export { formatErrorCode }

let writeFailure: (text: string) => void = () => undefined

/** Sends the raw text of each failure to `write`. */
export function setFailureLog(write: (text: string) => void): void {
  writeFailure = write
}

/** Writes the raw text of a failure, which the person is not shown, to the log. */
export function logFailure(text: string): void {
  if (text.trim() !== '') writeFailure(text)
}

/** Writes to the log why a call through the connections failed, and why each connection did. */
export function logCallFailure({ message, failures }: ConnectionCallFailure): void {
  logFailure([message, ...failures.map((one) => one.reason)].filter(Boolean).join('; '))
}

/**
 * Why a call failed: the message of a ReportedError, else the text of the status code, and empty for a canceled call.
 * What the core wrote about the failure goes to the log.
 */
export function formatError(error: unknown): string {
  const { code, rawMessage } = ConnectError.from(error)
  const text = formatErrorMessage(
    error instanceof ConnectError ? new ConnectError('', code) : error,
  )
  if (text !== '' && text !== rawMessage) logFailure(rawMessage)
  return text
}

/** The clauses of the phone for the status codes whose shared text does not fit under the title of a failed action. */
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
  const text = formatError(error)
  if (error instanceof ReportedError) return text
  const key = CALL_CLAUSES[ConnectError.from(error).code]
  return key ? t(key) : text
}

/** Why the core did not do an action, as a clause; empty when the action was canceled. */
export function formatCodeClause(errorCode: number): string {
  if (errorCode === NOTE_ERROR_CODE.CANCELED) return ''
  const key = CODE_CLAUSES[errorCode]
  return key ? t(key) : formatErrorCode(errorCode)
}
