/** The devices that joined the identity and the removals of them, over the devices the core lists. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { createIdentityApi } from '@/entities/identity'
import {
  NEW_IDENTITY,
  REMOVAL_PENDING,
  createScriptedIdentityRpc,
  type IdentityAnswer,
} from '@/shared/testing/identityWire'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { useDevices } from './useDevices'

const IMAC = { name: 'Studio iMac', fingerprint: '7C21 0A9F 33B8 E412 9D6C 05FA 81E7 2B90', addedAt: '2026-12-21T09:00:00Z' }

const PHONE = {
  name: 'Pixel 8',
  fingerprint: NEW_IDENTITY.deviceFingerprint,
  addedAt: '2026-12-15T10:00:00Z',
  isThis: true,
}

type Other = {
  name: string
  fingerprint: string
  addedAt: string
  isAddedWithWords?: boolean
  removal?: number
  removalDetail?: string
}

const createApi = (...others: Other[]) =>
  createIdentityApi(
    createScriptedIdentityRpc({ listDevices: () => ({ devices: [PHONE, ...others] }) }),
  )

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
    const api = createApi(IMAC)
    const storage = createMemoryStorage()
    const devices = useDevices(api, { reloadIdentity: () => Promise.resolve() }, storage)

    await devices.load()
    expect(devices.joined.value).toStrictEqual([
      {
        id: `identity/joined/${IMAC.fingerprint}`,
        title: 'Studio iMac joined the identity 21 December',
        detail: 'If it was not you, restore with the recovery words.',
        tone: 'info',
        section: 'account',
      },
    ])
    await devices.markSeen()

    const again = useDevices(api, { reloadIdentity: () => Promise.resolve() }, storage)
    await again.load()
    expect(again.joined.value).toStrictEqual([])
  })

  it('says that someone may have the recovery words when the words added the device', async () => {
    setNow('2026-12-21T12:00:00Z')
    const api = createApi({ ...IMAC, isAddedWithWords: true })
    const devices = useDevices(api, { reloadIdentity: () => Promise.resolve() }, createMemoryStorage())

    await devices.load()

    expect(devices.joined.value.map(({ title, detail }) => [title, detail])).toStrictEqual([
      [
        'Studio iMac joined the identity with the recovery words 21 December',
        'If it was not you, someone has your recovery words.',
      ],
    ])
  })

  it.each([
    {
      rule: 'linked before the phone',
      now: '2026-12-21T12:00:00Z',
      device: {
        name: 'Old tablet',
        fingerprint: '11AA 22BB 33CC 44DD 55EE 66FF 7700 8811',
        addedAt: '2026-12-01T09:00:00Z',
      },
    },
    { rule: 'linked more than 30 days ago', now: '2027-01-21T12:00:00Z', device: IMAC },
  ])('is not there for a device $rule', async ({ now, device }) => {
    setNow(now)
    const api = createApi(device)
    const devices = useDevices(api, { reloadIdentity: () => Promise.resolve() }, createMemoryStorage())

    await devices.load()

    expect(devices.rows.value).toHaveLength(2)
    expect(devices.joined.value).toStrictEqual([])
  })
})

it('leaves a dismissed device out after the next launch', async () => {
  setNow('2026-12-21T12:00:00Z')
  const api = createApi(IMAC)
  const storage = createMemoryStorage()
  const devices = useDevices(api, { reloadIdentity: () => Promise.resolve() }, storage)
  await devices.load()

  await devices.dismissJoined(`identity/joined/${IMAC.fingerprint}`)

  const again = useDevices(api, { reloadIdentity: () => Promise.resolve() }, storage)
  await again.load()
  expect(again.joined.value).toStrictEqual([])
})

it('keeps the row of a failed removal short and reports the failure once', async () => {
  const api = createApi({ ...IMAC, removal: 4, removalDetail: 'offline' })
  const onFailure = vi.fn()
  const devices = useDevices(
    api,
    { reloadIdentity: () => Promise.resolve(), onFailure },
    createMemoryStorage(),
  )

  await devices.load()
  await devices.load()

  expect(devices.rows.value[1]).toMatchObject({
    problem: 'Not removed',
    isRemoving: false,
    isRemovable: false,
  })
  expect(onFailure.mock.calls).toStrictEqual([
    [{ title: 'Studio iMac not removed', reason: '' }],
  ])
})

it('keeps the older device listed when a newer one is dismissed, also after the next launch', async () => {
  setNow('2026-12-22T12:00:00Z')
  const newer = { ...IMAC, name: 'Old tablet', fingerprint: '11AA 22BB', addedAt: '2026-12-22T09:00:00Z' }
  const api = createApi(IMAC, newer)
  const storage = createMemoryStorage()
  const devices = useDevices(api, { reloadIdentity: () => Promise.resolve() }, storage)
  await devices.load()

  await devices.dismissJoined(`identity/joined/${newer.fingerprint}`)

  const older = [`identity/joined/${IMAC.fingerprint}`]
  expect(devices.joined.value.map(({ id }) => id)).toStrictEqual(older)
  const again = useDevices(api, { reloadIdentity: () => Promise.resolve() }, storage)
  await again.load()
  expect(again.joined.value.map(({ id }) => id)).toStrictEqual(older)
})

describe('a removal under way', () => {
  function openDevices() {
    vi.useFakeTimers()
    const listDevices = vi.fn<IdentityAnswer<'listDevices'>>(() => ({
      devices: [PHONE, { ...IMAC, removal: REMOVAL_PENDING }],
    }))
    const api = createIdentityApi(createScriptedIdentityRpc({ listDevices }))
    const scope = effectScope()
    const devices = scope.run(() =>
      useDevices(api, { reloadIdentity: () => Promise.resolve() }, createMemoryStorage()),
    )
    if (!devices) throw new Error('no devices')
    return { devices, listDevices, scope }
  }

  async function wait(ms: number): Promise<void> {
    vi.advanceTimersByTime(ms)
    await flushPromises()
  }

  it('ends in the list once the server took it, and the list is read no more', async () => {
    const { devices, listDevices, scope } = openDevices()
    await devices.load()
    expect(devices.rows.value[1]?.isRemoving).toBe(true)

    await wait(2000)
    expect(devices.rows.value[1]?.isRemoving).toBe(true)
    listDevices.mockReturnValue({ devices: [PHONE] })
    await wait(2000)
    expect(devices.rows.value.map(({ name }) => name)).toStrictEqual(['Pixel 8'])

    await wait(10_000)
    expect(listDevices).toHaveBeenCalledTimes(3)
    scope.stop()
  })

  it('is read no more once the settings closed', async () => {
    const { devices, listDevices, scope } = openDevices()
    await devices.load()

    scope.stop()
    await wait(10_000)

    expect(listDevices).toHaveBeenCalledTimes(1)
  })
})
