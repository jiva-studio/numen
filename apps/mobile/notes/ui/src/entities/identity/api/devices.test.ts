/**
 * What the calls of the devices of the identity send to the core and what they make of its answers.
 */
import { describe, expect, it, vi } from 'vitest'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import {
  NEW_IDENTITY,
  OTHER_DEVICE,
  REMOVAL_PENDING,
  createScriptedIdentityRpc,
  type IdentityAnswer,
} from '@/shared/testing/identityWire'
import { createIdentityApi } from '@/entities/identity'

describe('createIdentityApi devices', () => {
  it('lists each device with its name, its fingerprint, its day and its marks', async () => {
    const api = createIdentityApi(
      createScriptedIdentityRpc({
        listDevices: () => ({
          devices: [
            {
              name: 'Pixel 8',
              fingerprint: NEW_IDENTITY.deviceFingerprint,
              addedAt: '2026-12-15T10:00:00Z',
              isThis: true,
            },
            {
              ...OTHER_DEVICE,
              addedAt: '2026-03-12T09:00:00Z',
              removal: REMOVAL_PENDING,
              removalDetail: 'waits for Numen Sync',
              isAddedWithWords: true,
            },
            { name: 'Old tablet', fingerprint: '11AA 22BB', addedAt: '2026-01-02T09:00:00Z', isRevoked: true },
          ],
        }),
      }),
    )

    expect(await api.devices.list()).toStrictEqual({
      ok: true,
      value: [
        {
          name: 'Pixel 8',
          fingerprint: NEW_IDENTITY.deviceFingerprint,
          addedAt: '2026-12-15T10:00:00Z',
          isThis: true,
          isRevoked: false,
          removal: 'none',
          removalDetail: '',
          isAddedWithWords: false,
        },
        {
          name: OTHER_DEVICE.name,
          fingerprint: OTHER_DEVICE.fingerprint,
          addedAt: '2026-03-12T09:00:00Z',
          isThis: false,
          isRevoked: false,
          removal: 'pending',
          removalDetail: 'waits for Numen Sync',
          isAddedWithWords: true,
        },
        {
          name: 'Old tablet',
          fingerprint: '11AA 22BB',
          addedAt: '2026-01-02T09:00:00Z',
          isThis: false,
          isRevoked: true,
          removal: 'none',
          removalDetail: '',
          isAddedWithWords: false,
        },
      ],
    })
  })

  it('revokes the device of the fingerprint', async () => {
    const revokeDevice = vi.fn<IdentityAnswer<'revokeDevice'>>(() => ({}))
    const api = createIdentityApi(createScriptedIdentityRpc({ revokeDevice }))

    expect(await api.devices.revoke(OTHER_DEVICE.fingerprint)).toStrictEqual({
      ok: true,
      value: undefined,
    })

    expect(revokeDevice.mock.calls.map(([sent]) => sent.fingerprint)).toStrictEqual([
      OTHER_DEVICE.fingerprint,
    ])
  })

  it.each([
    ['a device was added during the revoke', WIRE_ERROR_CODE.REVOKE_RACED, 'a device was just added, check the list'],
    ['the phone cannot revoke itself', WIRE_ERROR_CODE.NOT_ALLOWED_THIS_DEVICE, 'This device cannot revoke itself.'],
    ['the device is the last one', WIRE_ERROR_CODE.LAST_DEVICE, 'this is the last device of the identity'],
    ['another device removed the device first', WIRE_ERROR_CODE.NOT_FOUND, 'the device was already removed'],
  ])('says that %s', async (_reason, code, text) => {
    const api = createIdentityApi(createScriptedIdentityRpc({ revokeDevice: () => ({ error: code }) }))

    expect(await api.devices.revoke(OTHER_DEVICE.fingerprint)).toStrictEqual({
      ok: false,
      error: text,
    })
  })
})

describe('createIdentityApi delete', () => {
  it('deletes the identity from the phone', async () => {
    const deleteIdentity = vi.fn<IdentityAnswer<'deleteIdentity'>>(() => ({}))
    const api = createIdentityApi(createScriptedIdentityRpc({ deleteIdentity }))

    expect(await api.delete()).toStrictEqual({ ok: true, value: undefined })

    expect(deleteIdentity).toHaveBeenCalledTimes(1)
  })
})
