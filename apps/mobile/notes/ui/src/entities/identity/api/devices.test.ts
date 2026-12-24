/**
 * What the calls of the devices of the identity send to the core and what they make of its answers.
 */
import { describe, expect, it } from 'vitest'
import { OTHER_DEVICE } from '@/shared/testing/devicesCore'
import { RECOVERY_WORDS, createIdentityCore } from '@/shared/testing/identityCore'
import { createIdentityApi } from '@/entities/identity'

const createPhoneWithIdentity = async (options: Parameters<typeof createIdentityCore>[0] = {}) => {
  const core = createIdentityCore(options)
  const api = createIdentityApi(core.rpc)
  const created = await api.createIdentity(RECOVERY_WORDS)
  if (!created.ok) throw new Error(created.error)
  return { core, api, phone: created.value.deviceFingerprint }
}

describe('createIdentityApi devices', () => {
  it('lists the phone and the other device of the identity', async () => {
    const { api, phone } = await createPhoneWithIdentity()

    expect(await api.devices.list()).toStrictEqual({
      ok: true,
      value: [
        {
          name: 'Pixel 8',
          fingerprint: phone,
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
          removal: 'none',
          removalDetail: '',
          isAddedWithWords: false,
        },
      ],
    })
  })

  it('revokes the other device, which the list then shows as pending removal', async () => {
    const { api } = await createPhoneWithIdentity()

    expect(await api.devices.revoke(OTHER_DEVICE.fingerprint)).toStrictEqual({
      ok: true,
      value: undefined,
    })

    const listed = await api.devices.list()
    const other = listed.ok ? listed.value.find(({ isThis }) => !isThis) : undefined
    expect(other?.removal).toBe('pending')
  })

  it('says in one short clause that a device was added during the revoke', async () => {
    const { api } = await createPhoneWithIdentity({ isRevokeRaced: true })

    expect(await api.devices.revoke(OTHER_DEVICE.fingerprint)).toStrictEqual({
      ok: false,
      error: 'a device was just added, check the list',
    })
  })

  it('says that the phone cannot revoke itself', async () => {
    const { api, phone } = await createPhoneWithIdentity()

    expect(await api.devices.revoke(phone)).toStrictEqual({
      ok: false,
      error: 'This device cannot revoke itself.',
    })
  })

  it('passes on the words of the core for a device it does not know', async () => {
    const { api } = await createPhoneWithIdentity()

    expect(await api.devices.revoke('0000 0000 0000 0000')).toStrictEqual({
      ok: false,
      error: 'no active device has this fingerprint',
    })
  })
})

describe('createIdentityApi delete', () => {
  it('deletes the identity from the phone', async () => {
    const { core, api } = await createPhoneWithIdentity()

    expect(await api.delete()).toStrictEqual({ ok: true, value: undefined })

    expect(core.calls.deleteIdentity).toBe(1)
    expect(await api.getIdentity()).toStrictEqual({ ok: true, value: undefined })
  })
})
