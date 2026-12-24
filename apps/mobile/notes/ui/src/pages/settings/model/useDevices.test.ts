/** The notes of the devices that joined the identity since the Account page was last left, against the identity calls of the core. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createIdentityApi } from '@/entities/identity'
import { RECOVERY_WORDS, createIdentityCore } from '@/shared/testing/identityCore'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { useDevices } from './useDevices'

const IMAC = { name: 'Studio iMac', fingerprint: '7C21 0A9F 33B8 E412 9D6C 05FA 81E7 2B90' }

const createPhone = async () => {
  const core = createIdentityCore()
  const api = createIdentityApi(core.rpc)
  const created = await api.createIdentity(RECOVERY_WORDS)
  if (!created.ok) throw new Error(created.error)
  return { core, api }
}

const setNow = (now: string): void => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date(now))
}

afterEach(() => {
  vi.useRealTimers()
})

describe('the note of a device that joined the identity', () => {
  it('is listed until the page was left once', async () => {
    setNow('2026-12-21T12:00:00Z')
    const { core, api } = await createPhone()
    core.addDevice(IMAC)
    const storage = createMemoryStorage()
    const devices = useDevices(api, { reloadIdentity: () => Promise.resolve() }, storage)

    await devices.load()
    expect(devices.joined.value).toStrictEqual([
      'Studio iMac joined the identity 21 December. If it was not you, restore with the recovery words.',
    ])
    await devices.markSeen()

    const again = useDevices(api, { reloadIdentity: () => Promise.resolve() }, storage)
    await again.load()
    expect(again.joined.value).toStrictEqual([])
  })

  it('says that someone may have the recovery words when the words added the device', async () => {
    setNow('2026-12-21T12:00:00Z')
    const { core, api } = await createPhone()
    core.addDevice({ ...IMAC, isAddedWithWords: true })
    const devices = useDevices(api, { reloadIdentity: () => Promise.resolve() }, createMemoryStorage())

    await devices.load()

    expect(devices.joined.value).toStrictEqual([
      'Studio iMac joined the identity with the recovery words 21 December. If it was not you, someone has your recovery words.',
    ])
  })

  it('is not there for a device linked before the phone or more than 30 days ago', async () => {
    setNow('2027-01-21T12:00:00Z')
    const { core, api } = await createPhone()
    core.addDevice(IMAC)
    core.addDevice({ name: 'Old tablet', fingerprint: '11AA 22BB 33CC 44DD 55EE 66FF 7700 8811', addedAt: '2026-12-01T09:00:00Z' })
    const devices = useDevices(api, { reloadIdentity: () => Promise.resolve() }, createMemoryStorage())

    await devices.load()

    expect(devices.joined.value).toStrictEqual([])
  })
})
