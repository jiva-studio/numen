/** The identity of this device as the window reads it, and the refusals of IdentityService. */
import { ErrorCode as ProtoErrorCode, type IdentityInfo as ProtoIdentityInfo } from '@numen/protocol'
import { asFailure, asValue, formatErrorCodeMessage, type Failure, type Result } from '@numen/result'

/** What a person can see of the identity of this device; isBackedUp is false while this device keeps the recovery words. */
export interface IdentityInfo {
  readonly accountFingerprint: string
  readonly deviceFingerprint: string
  readonly deviceName: string
  readonly deviceAddedAt: string
  readonly isRevoked: boolean
  readonly keyEpoch: number
  readonly isBackedUp: boolean
}


/** Why a call of the identity was refused. */
type IdentityErrorCode =
  | 'invalidWords'
  | 'identityExists'
  | 'keyStoreFailed'
  | 'invalidSheets'
  | 'notEnoughSheets'
  | 'otherAccount'
  | 'linkActive'
  | 'noLink'
  | 'linkTextInvalid'
  | 'lastDevice'
  | 'revokeRaced'
  | 'notAllowedThisDevice'
  | 'noIdentity'
  | 'deviceRevoked'
  | 'unknownDevice'
  | 'invalidChainMark'
  | 'chainOutdated'
  | 'restorePending'
  | 'noKeptWords'
  | 'checkFailed'
  | 'failed'

/** A served refusal with the reason the core gives. */
export type IdentityFailure = Failure<IdentityErrorCode>

export const readInfo = (info: ProtoIdentityInfo): IdentityInfo => ({
  accountFingerprint: info.accountFingerprint,
  deviceFingerprint: info.deviceFingerprint,
  deviceName: info.deviceName,
  deviceAddedAt: info.deviceAddedAt,
  isRevoked: info.isRevoked,
  keyEpoch: info.keyEpoch,
  isBackedUp: info.isBackedUp,
})

const ERROR_CODES: Partial<Record<ProtoErrorCode, IdentityErrorCode>> = {
  [ProtoErrorCode.INVALID_WORDS]: 'invalidWords',
  [ProtoErrorCode.ALREADY_EXISTS]: 'identityExists',
  [ProtoErrorCode.KEY_STORE_FAILED]: 'keyStoreFailed',
  [ProtoErrorCode.INVALID_SHEETS]: 'invalidSheets',
  [ProtoErrorCode.NOT_ENOUGH_SHEETS]: 'notEnoughSheets',
  [ProtoErrorCode.OTHER_ACCOUNT]: 'otherAccount',
  [ProtoErrorCode.LINK_ACTIVE]: 'linkActive',
  [ProtoErrorCode.NO_LINK]: 'noLink',
  [ProtoErrorCode.LINK_TEXT_INVALID]: 'linkTextInvalid',
  [ProtoErrorCode.LAST_DEVICE]: 'lastDevice',
  [ProtoErrorCode.REVOKE_RACED]: 'revokeRaced',
  [ProtoErrorCode.NOT_ALLOWED_THIS_DEVICE]: 'notAllowedThisDevice',
  [ProtoErrorCode.NO_IDENTITY]: 'noIdentity',
  [ProtoErrorCode.DEVICE_REVOKED]: 'deviceRevoked',
  [ProtoErrorCode.NOT_FOUND]: 'unknownDevice',
  [ProtoErrorCode.INVALID]: 'invalidChainMark',
  [ProtoErrorCode.CHAIN_OUTDATED]: 'chainOutdated',
  [ProtoErrorCode.CONFLICT]: 'restorePending',
  [ProtoErrorCode.CANCELED]: 'checkFailed',
}

const readErrorCode = (code: ProtoErrorCode): IdentityErrorCode | undefined => {
  if (code === ProtoErrorCode.UNSPECIFIED) return undefined
  return ERROR_CODES[code] ?? 'failed'
}

export interface Refusal {
  error: ProtoErrorCode
  detail: string
}

export const readFailure = (answer: Refusal): IdentityFailure | undefined => {
  const error = readErrorCode(answer.error)
  return error === undefined
    ? undefined
    : { error, message: answer.detail || formatErrorCodeMessage(answer.error) }
}

export const readAnswer = <T, U>(
  answer: Refusal,
  { value, read, missing }: { value: U | undefined; read: (value: U) => T; missing: string },
): Result<T, IdentityFailure> => {
  const failure = readFailure(answer)
  if (failure !== undefined) {
    return asFailure<IdentityFailure>(failure)
  }
  if (value === undefined) {
    return asFailure<IdentityFailure>({ error: 'keyStoreFailed', message: missing })
  }
  return asValue(read(value))
}

export const readStartAnswer = (answer: Refusal): Result<undefined, IdentityFailure> => {
  const failure = readFailure(answer)
  return failure === undefined ? asValue(undefined) : asFailure(failure)
}
