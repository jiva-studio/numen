/** The text a refusal of the identity calls shows, and a call whose thrown error becomes that text. */
import type { IdentityFailure } from '@numen/core-client'
import { asFailure, type Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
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

export function describeFailure(failure: IdentityFailure): string {
  const key = FAILURE_TEXTS[failure.error]
  return key ? t(key) : failure.message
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
