/** The text a refusal of the identity calls shows, and a call whose thrown error becomes that text. */
import { WIRE_ERROR_CODE, type IdentityFailure } from '@numen/core-client'
import { asFailure, type Result } from '@numen/result'
import { formatError, formatErrorCode, logFailure } from '@/shared/api/errors'
import { t, type TextKey } from '@/shared/lib/t'

const FAILURE_TEXTS: Readonly<Partial<Record<IdentityFailure['error'], TextKey>>> = {
  invalidWords: 'identity.failures.invalidWords',
  identityExists: 'identity.failures.identityExists',
  keyStoreFailed: 'identity.failures.keyStoreFailed',
  noKeptWords: 'identity.failures.noKeptWords',
  linkTextInvalid: 'identity.failures.linkTextInvalid',
  linkActive: 'identity.failures.linkActive',
  noLink: 'identity.failures.noLink',
  lastDevice: 'identity.failures.lastDevice',
  revokeRaced: 'identity.failures.revokeRaced',
  notAllowedThisDevice: 'identity.failures.notAllowedThisDevice',
}

const FAILURE_CLAUSES: Readonly<Partial<Record<IdentityFailure['error'], TextKey>>> = {
  keyStoreFailed: 'identity.clauses.keyStoreFailed',
  lastDevice: 'identity.clauses.lastDevice',
  revokeRaced: 'identity.clauses.revokeRaced',
  unknownDevice: 'identity.clauses.unknownDevice',
}

/** The codes of the core for the refusals the phone has no text of its own for. */
const FAILURE_CODES: Readonly<Partial<Record<IdentityFailure['error'], number>>> = {
  invalidSheets: WIRE_ERROR_CODE.INVALID_SHEETS,
  notEnoughSheets: WIRE_ERROR_CODE.NOT_ENOUGH_SHEETS,
  otherAccount: WIRE_ERROR_CODE.OTHER_ACCOUNT,
  noIdentity: WIRE_ERROR_CODE.NO_IDENTITY,
  deviceRevoked: WIRE_ERROR_CODE.DEVICE_REVOKED,
  invalidChainMark: WIRE_ERROR_CODE.INVALID,
  chainOutdated: WIRE_ERROR_CODE.CHAIN_OUTDATED,
  checkFailed: WIRE_ERROR_CODE.CANCELED,
}

export function describeFailure(failure: IdentityFailure): string {
  const key = FAILURE_TEXTS[failure.error] ?? FAILURE_CLAUSES[failure.error]
  if (key) return t(key)
  logFailure(failure.message)
  const code = FAILURE_CODES[failure.error]
  return code === undefined ? t('errors.internal') : formatErrorCode(code)
}

/** Why an action was refused, short enough to stand under the title of a failed action. */
export function formatFailureClause(failure: IdentityFailure): string {
  const key = FAILURE_CLAUSES[failure.error]
  return key ? t(key) : describeFailure(failure)
}

export async function runCall<T>(
  call: () => Promise<Result<T, string>>,
  format: (error: unknown) => string = formatError,
): Promise<Result<T, string>> {
  try {
    return await call()
  } catch (error) {
    return asFailure(format(error))
  }
}
