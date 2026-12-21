/** The notes of the devices linked since the Account page was last left, against the identity calls of the core. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createIdentityApi } from '@/entities/identity'
import { RECOVERY_WORDS, createIdentityCore } from '@/shared/testing/identityCore'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { useDevices } from './useDevices'

const JOINED =
  'Studio iMac joined the identity 21 December. If it was not you, restore with the recovery words.'

const createPhone = async () => {
  const core = createIdentityCore()
  const api = createIdentityApi(core.rpc)
  const created = await api.createIdentity(RECOVERY_WORDS)
  if (!created.ok) throw new Error(created.error)
  return { core, api }
}

afterEach(() => {
  vi.useRealTimers()
})

describe('useDevices', () => {
  it('notes a device linked after the phone until the page was left once', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-12-21T12:00:00Z'))
    const { core, api } = await createPhone()
    core.addDevice({ name: 'Studio iMac', fingerprint: '7C21 0A9F' })
    const storage = createMemoryStorage()
    const devices = useDevices(api, () => Promise.resolve(), storage)

    await devices.load()
    expect(devices.joined.value).toStrictEqual([JOINED])
    await devices.markSeen()

    const again = useDevices(api, () => Promise.resolve(), storage)
    await again.load()
    expect(again.joined.value).toStrictEqual([])
  })

  it('notes no device linked before the phone or more than 30 days ago', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2027-01-21T12:00:00Z'))
    const { core, api } = await createPhone()
    core.addDevice({ name: 'Studio iMac', fingerprint: '7C21 0A9F' })
    const devices = useDevices(api, () => Promise.resolve(), createMemoryStorage())

    await devices.load()

    expect(devices.joined.value).toStrictEqual([])
  })
})
