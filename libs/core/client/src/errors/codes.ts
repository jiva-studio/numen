/** The message text for each error code a command can return. */
import { ErrorCode as ProtoErrorCode } from '@numen/protocol'
import { type ErrorCode, formatErrorCodeMessage } from '@numen/result'

/** The error code of the schema each of the window's codes is worded by. */
const PROTO_BY_CODE: Record<Exclude<ErrorCode, 'unreachable'>, ProtoErrorCode> = {
  notFound: ProtoErrorCode.NOT_FOUND,
  notANote: ProtoErrorCode.NOT_A_NOTE,
  notText: ProtoErrorCode.NOT_TEXT,
  tooLarge: ProtoErrorCode.TOO_LARGE,
  bodyUnwritable: ProtoErrorCode.BODY_UNWRITABLE,
  unreadable: ProtoErrorCode.UNREADABLE,
  alreadyExists: ProtoErrorCode.ALREADY_EXISTS,
  invalidName: ProtoErrorCode.INVALID_NAME,
  readOnly: ProtoErrorCode.READ_ONLY,
}

/** The message shown when the vault did not respond at all. */
const UNREACHABLE = 'vault unreachable'

/** The message for one error code. */
export const getErrorWords = (code: ErrorCode): string =>
  code === 'unreachable' ? UNREACHABLE : formatErrorCodeMessage(PROTO_BY_CODE[code])

/** The code the window words for a code given as text, and `unreadable` for one it has no words for. */
export const getKnownErrorCode = (code: string): ErrorCode =>
  code in PROTO_BY_CODE || code === 'unreachable' ? (code as ErrorCode) : 'unreadable'
