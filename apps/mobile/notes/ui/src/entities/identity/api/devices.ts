/** The calls of the devices of the identity: the list of them and the revoke of one. */
import { createDevicesClient } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause } from '@/shared/api/errors'
import type { PhoneDevice } from '../lib/devices'
import { describeFailure, formatFailureClause, runCall } from './failure'

export interface DevicesApi {
  /** The devices of the identity: the active ones, then the revoked ones. */
  list(): Promise<Result<readonly PhoneDevice[], string>>
  /** Revokes the device with the fingerprint; the core carries the revoke to the account server. */
  revoke(fingerprint: string): Promise<Result<undefined, string>>
}

export function createDevicesApi(rpc: MobileClients['identity']): DevicesApi {
  const devices = createDevicesClient(rpc)
  return {
    list: () =>
      runCall(async () => {
        const listed = await devices.listDevices()
        if (!listed.ok) return asFailure(describeFailure(listed.error))
        return asValue(
          listed.value.map((device): PhoneDevice => ({
            name: device.name,
            fingerprint: device.fingerprint,
            addedAt: device.addedAt,
            isThis: device.isThis,
            isRevoked: device.isRevoked,
            removal: device.removal,
            removalDetail: device.removalDetail,
            isAddedWithWords: device.isAddedWithWords,
          })),
        )
      }),
    revoke: (fingerprint) =>
      runCall(async () => {
        const revoked = await devices.revokeDevice(fingerprint)
        return revoked.ok ? asValue(undefined) : asFailure(formatFailureClause(revoked.error).toUpperCase())
      }, formatCallClause),
  }
}
