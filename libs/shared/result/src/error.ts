/**
 * User-facing error messages. Each message is a clause, displayed after text
 * that identifies the failing item (a note title, a row), and a caller that
 * needs a full sentence composes one from it.
 *
 * A connection fault is recognized by its shape and not by its class: every package that holds the
 * transport has its own copy of it, and an `instanceof` of this package's copy would miss the
 * faults of the others.
 */
import { getMessage, type MessageKey } from './messages'

/** The message for failures with no more precise description. */
const UNEXPECTED: MessageKey = 'internalError'

/** The status codes of a connection, as the transport numbers them. */
const STATUS = {
  Canceled: 1,
  Unknown: 2,
  InvalidArgument: 3,
  DeadlineExceeded: 4,
  NotFound: 5,
  AlreadyExists: 6,
  PermissionDenied: 7,
  ResourceExhausted: 8,
  FailedPrecondition: 9,
  Aborted: 10,
  OutOfRange: 11,
  Unimplemented: 12,
  Internal: 13,
  Unavailable: 14,
  DataLoss: 15,
  Unauthenticated: 16,
} as const

/**
 * Messages by connection status code. Unknown is the code a lost connection
 * produces; a code that nothing here produces gets a message that states only
 * what is known.
 */
const TROUBLE: Readonly<Partial<Record<number, MessageKey>>> = {
  [STATUS.Unknown]: 'notResponding',
  [STATUS.InvalidArgument]: 'invalidRequest',
  [STATUS.DeadlineExceeded]: 'requestTimedOut',
  [STATUS.NotFound]: 'notFound',
  [STATUS.AlreadyExists]: UNEXPECTED,
  [STATUS.PermissionDenied]: UNEXPECTED,
  [STATUS.ResourceExhausted]: UNEXPECTED,
  [STATUS.FailedPrecondition]: 'notPossibleNow',
  [STATUS.Aborted]: UNEXPECTED,
  [STATUS.OutOfRange]: UNEXPECTED,
  [STATUS.Unimplemented]: 'notSupportedByBuild',
  [STATUS.Internal]: UNEXPECTED,
  [STATUS.Unavailable]: 'busy',
  [STATUS.DataLoss]: UNEXPECTED,
  [STATUS.Unauthenticated]: UNEXPECTED,
}

/** The name of a connection fault. */
const CONNECT_ERROR = 'ConnectError'

/** The name of an error whose message is shown as it is. Other errors carry backend or platform text and are shown by their code. */
const REPORTED = 'ReportedError'

/** The name of the error a cancelled fetch rejects with. */
const ABORT_ERROR = 'AbortError'

const hasName = (error: unknown, name: string): error is { readonly name: string } =>
  typeof error === 'object' && error !== null && 'name' in error && error.name === name

const isReportedError = (error: unknown): error is { readonly message: string } =>
  hasName(error, REPORTED) && 'message' in error && typeof error.message === 'string'

const isConnectFault = (error: unknown): error is { readonly code: number } =>
  hasName(error, CONNECT_ERROR) && 'code' in error && typeof error.code === 'number'

const getStatus = (error: unknown): number => {
  if (isConnectFault(error)) return error.code
  return hasName(error, ABORT_ERROR) ? STATUS.Canceled : STATUS.Unknown
}

/**
 * An error whose message is shown as it is.
 * Other errors carry backend or platform text and are shown by their code.
 */
export class ReportedError extends Error {
  constructor(message: string) {
    super(message)
    this.name = REPORTED
  }
}

/**
 * The message for a caught error, shown to the user who awaited the result; empty for a call the
 * caller cancelled.
 */
export const formatErrorMessage = (error: unknown): string => {
  const reported = isReportedError(error) ? error.message.trim() : ''
  if (reported) return reported
  const code = getStatus(error)
  return code === STATUS.Canceled ? '' : getMessage(TROUBLE[code] ?? UNEXPECTED)
}

/** The messages that say only that a call failed, and not why. */
const GENERIC_MESSAGES: readonly MessageKey[] = [
  'notResponding',
  'internalError',
  'requestTimedOut',
]

/** Whether the message says only that a call failed, and not why. */
export const isGenericMessage = (message: string): boolean =>
  GENERIC_MESSAGES.some((key) => getMessage(key) === message)

/**
 * The message for each error code in the schema, by the number the schema gives it. A test of the
 * core client keeps this table complete against the schema.
 */
const ERROR_CODE_MESSAGES: Readonly<Partial<Record<number, MessageKey>>> = {
  0: 'noteUnreadable',
  1: 'noteNotInVault',
  2: 'notANote',
  3: 'notATextFile',
  4: 'noteTooLarge',
  5: 'textStartsWithFrontmatter',
  6: 'frontmatterUnreadable',
  7: 'fileNameTaken',
  8: 'invalidNoteName',
  9: 'noteChangedOnDisk',
  10: 'noVaultOpen',
  11: 'pathOutsideVault',
  12: 'fileHeldByProgram',
  13: 'noteNotChangeable',
  14: 'noteNotChanged',
  15: 'invalidArgument',
  16: 'notOwned',
  17: 'serviceUnavailable',
  18: 'noWindow',
  19: 'operationTimedOut',
  20: 'operationCanceled',
  21: 'noConnection',
  22: 'everyConnectionFailed',
  23: 'stoppedByProvider',
  24: 'vaultCopy',
  25: 'vaultOverlaps',
  26: 'lastVault',
  27: 'vaultOpen',
  28: 'noTrash',
  29: 'unsavedChanges',
  30: 'licenseActivationLimit',
  31: 'licenseExpired',
  32: 'licenseDisabled',
  33: 'licenseOtherProduct',
  34: 'keyStoreFailed',
  35: 'connectionTypeUnavailable',
  36: 'noSearchModel',
  37: 'searchRecipeMismatch',
  38: 'limitExceeded',
  39: 'hashMismatch',
  40: 'rangeOutsideFile',
  41: 'vaultReadOnly',
  42: 'fileNotOnDevice',
  43: 'pathTaken',
  44: 'fileHasOtherChanges',
  45: 'invalidRecoveryWords',
  46: 'invalidSheets',
  47: 'moreSheetsNeeded',
  48: 'proofOfOtherAccount',
  49: 'noIdentity',
  50: 'linkInProgress',
  51: 'noLinkInProgress',
  52: 'lastDevice',
  53: 'deviceAddedDuringRevoke',
  54: 'deviceRevokesItself',
  55: 'deviceRevoked',
  56: 'serverHistoryOutdated',
  57: 'wrongPassphrase',
  58: 'emptyPassphrase',
  59: 'invalidLinkText',
  60: 'folderAtPath',
  61: 'sealedDataNotOpened',
  62: 'noPendingRestore',
  63: 'invalidAccountChain',
  64: 'noPendingRevoke',
  65: 'searchVectorsInUse',
}

/** The message for one error code; empty when there was no error. */
export const formatErrorCodeMessage = (errorCode: number | undefined): string =>
  errorCode === undefined ? '' : getMessage(ERROR_CODE_MESSAGES[errorCode] ?? UNEXPECTED)
