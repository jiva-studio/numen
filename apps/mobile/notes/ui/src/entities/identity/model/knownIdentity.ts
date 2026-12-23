import { asValue, type Result } from '@numen/result'
import { createKnownValue, type KnownValue } from '@/shared/model/knownValue'
import type { IdentityApi } from '../api/identity'
import type { PhoneIdentity } from '../lib/identity'

/** The identity of the phone: null when it has none, undefined while it is not known whether it has one. */
export type KnownIdentity = KnownValue<PhoneIdentity | null | undefined>

export const createKnownIdentity = (): KnownIdentity =>
  createKnownValue<PhoneIdentity | null | undefined>(undefined)

/** Reads the identity of the phone into `known`. */
export const readIdentity = (
  known: KnownIdentity,
  api: Pick<IdentityApi, 'getIdentity'>,
): Promise<Result<PhoneIdentity | null | undefined, string>> =>
  known.update(async () => {
    const found = await api.getIdentity()
    return found.ok ? asValue(found.value ?? null) : found
  })
