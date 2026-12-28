import { t } from '@/shared/lib/t'
import type { IdentityErrorCode, IdentityFailure } from './types'

const FAILURE_KEYS = {
  invalidWords: 'identity.invalidWords',
  identityExists: 'identity.exists',
  keyStoreFailed: 'identity.keyStoreFailed',
  notEnoughSheets: 'identity.notEnoughSheets',
  invalidSheets: 'identity.invalidSheets',
  noIdentity: 'identity.none',
  lastDevice: 'devices.last',
  revokeRaced: 'devices.revokeRaced',
  notAllowedThisDevice: 'devices.notThis',
  unknownDevice: 'devices.unknown',
  linkTextInvalid: 'link.invalidText',
  linkActive: 'link.active',
  noLink: 'link.none',
  noKeptWords: 'identity.noKeptWords',
} as const satisfies Partial<Record<IdentityErrorCode, string>>

/** What the identity store reports when the core refuses an identity call. */
export const describeFailure = (
  failure: IdentityFailure,
  proves: 'words' | 'sheets' = 'sheets',
): string => {
  if (failure.error === 'otherAccount') {
    return proves === 'words' ? t('identity.otherWords') : t('identity.otherSheets')
  }
  if (failure.error === 'checkFailed') return ''
  return failure.error in FAILURE_KEYS
    ? t(FAILURE_KEYS[failure.error as keyof typeof FAILURE_KEYS])
    : failure.message
}
