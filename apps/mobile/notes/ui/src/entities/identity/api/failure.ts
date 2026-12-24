/** The text a refusal of the identity calls shows, and a call whose thrown error becomes that text. */
import type { IdentityFailure } from '@numen/core-client'
import { asFailure, type Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import { WORDS } from '../words'

const FAILURE_TEXTS: Readonly<Partial<Record<IdentityFailure['error'], string>>> = {
  invalidWords: WORDS.invalidWords,
  identityExists: WORDS.identityExists,
  keyStoreFailed: WORDS.keyStoreFailed,
  noKeptWords: WORDS.noKeptWords,
  linkTextInvalid: WORDS.linkTextInvalid,
  linkActive: WORDS.linkActive,
  lastDevice: WORDS.lastDevice,
  revokeRaced: WORDS.revokeRaced,
  notAllowedThisDevice: WORDS.notAllowedThisDevice,
}

const FAILURE_CLAUSES: Readonly<Partial<Record<IdentityFailure['error'], string>>> = WORDS.clauses

export const describeFailure = (failure: IdentityFailure): string =>
  FAILURE_TEXTS[failure.error] ?? failure.message

/** Why an action was refused, short enough to stand under the title of a failed action. */
export const formatFailureClause = (failure: IdentityFailure): string =>
  FAILURE_CLAUSES[failure.error] ?? describeFailure(failure)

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
