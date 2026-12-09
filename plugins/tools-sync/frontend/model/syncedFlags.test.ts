import { describe, expect, it, vi } from 'vitest'
import type { VaultsClient } from '../api/vaults'
import { createSyncedFlags } from './syncedFlags'
import { NO_TRANSFER } from '../ui/testing/vaultFixture'

type Listed = Awaited<ReturnType<VaultsClient['listVaults']>>['vaults'][number]

const vault = (id: string, state: Listed['state']): Listed => ({
  id,
  name: id,
  path: `/${id}`,
  state,
  lastSyncedAt: '',
  remoteId: `remote-${id}`,
  conflictCount: 0,
  ...NO_TRANSFER,
  problem: '',
})

const status = (hasIdentity: boolean): Awaited<ReturnType<VaultsClient['getStatus']>> => ({
  hasIdentity,
  isSyncChosen: hasIdentity,
  isReachable: hasIdentity,
  items: [],
})

const setup = (
  listVaults: VaultsClient['listVaults'],
  getStatus: VaultsClient['getStatus'] = () => Promise.resolve(status(true)),
) => {
  const set = vi.fn<(vaultId: string, key: string, value: boolean) => void>()
  const onIdentityChange = vi.fn<() => void>()
  const synced = createSyncedFlags({
    client: { listVaults, getStatus },
    flags: { setFlag: set },
    getVaultIds: () => ['sea', 'hill', 'lake'],
    onIdentityChange,
  })
  return { set, synced, onIdentityChange }
}

describe('the isSynced flag of the vaults', () => {
  it('is true for a connected vault and false for any other vault of the window', async () => {
    const { set, synced } = setup(() =>
      Promise.resolve({ vaults: [vault('sea', 'connected'), vault('hill', 'notConnected')] }),
    )

    await synced.refresh()

    expect(set.mock.calls.filter((one) => one[1] === 'isSynced')).toStrictEqual([
      ['sea', 'isSynced', true],
      ['hill', 'isSynced', false],
      ['lake', 'isSynced', false],
    ])
  })

  it('is false for every vault where the list cannot be read', async () => {
    const { set, synced } = setup(() => Promise.reject(new Error('no identity')))

    await synced.refresh()

    expect(
      set.mock.calls.filter((one) => one[1] === 'isSynced').map((one) => one[2]),
    ).toStrictEqual([false, false, false])
  })

  it('clears partial connected flags if iterating vaults throws mid-way', async () => {
    const broken = {
      *[Symbol.iterator]() {
        yield vault('sea', 'connected')
        throw new Error('corrupt')
      },
    } as unknown as Listed[]
    const { set, synced } = setup(() => Promise.resolve({ vaults: broken }))

    await synced.refresh()

    expect(set.mock.calls.filter((one) => one[1] === 'isSynced')).toStrictEqual([
      ['sea', 'isSynced', false],
      ['hill', 'isSynced', false],
      ['lake', 'isSynced', false],
    ])
  })

  it('refreshes immediately on start, repeats on the configured interval, and stops on stop', async () => {
    vi.useFakeTimers()
    try {
      const listVaults = vi.fn<VaultsClient['listVaults']>(() =>
        Promise.resolve({ vaults: [vault('sea', 'connected')] }),
      )
      const setFlag = vi.fn()
      const synced = createSyncedFlags({
        client: { listVaults, getStatus: () => Promise.resolve(status(true)) },
        flags: { setFlag },
        getVaultIds: () => ['sea'],
        onIdentityChange: () => undefined,
        refreshEveryMs: 1000,
      })

      synced.start()
      await Promise.resolve()
      expect(listVaults).toHaveBeenCalledTimes(1)

      await vi.advanceTimersByTimeAsync(1000)
      expect(listVaults).toHaveBeenCalledTimes(2)

      synced.stop()
      await vi.advanceTimersByTimeAsync(5000)
      expect(listVaults).toHaveBeenCalledTimes(2)
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('the change of the identity of this device', () => {
  const noVaults: VaultsClient['listVaults'] = () => Promise.resolve({ vaults: [] })

  it('calls onIdentityChange once the first refresh knows whether the device has an identity', async () => {
    const { synced, onIdentityChange } = setup(noVaults)

    await synced.refresh()
    await synced.refresh()

    expect(onIdentityChange).toHaveBeenCalledTimes(1)
  })

  it('calls onIdentityChange when the identity is deleted, and again when one is made', async () => {
    let hasIdentity = true
    const { synced, onIdentityChange } = setup(noVaults, () => Promise.resolve(status(hasIdentity)))
    await synced.refresh()
    onIdentityChange.mockClear()

    hasIdentity = false
    await synced.refresh()
    expect(onIdentityChange).toHaveBeenCalledTimes(1)

    hasIdentity = true
    await synced.refresh()
    expect(onIdentityChange).toHaveBeenCalledTimes(2)
  })

  it('counts a status that cannot be read as no identity', async () => {
    const { synced, onIdentityChange } = setup(noVaults, () => Promise.reject(new Error('stopped')))
    await synced.refresh()
    onIdentityChange.mockClear()

    await synced.refresh()

    expect(onIdentityChange).not.toHaveBeenCalled()
  })
})

describe('the hasIdentity flag of the vaults', () => {
  const noVaults: VaultsClient['listVaults'] = () => Promise.resolve({ vaults: [] })
  const getFlag = (set: ReturnType<typeof setup>['set'], id: string): boolean | undefined =>
    set.mock.calls.filter((one) => one[0] === id && one[1] === 'hasIdentity').at(-1)?.[2]

  it('is true for every vault while the device has an identity', async () => {
    const { set, synced } = setup(noVaults)

    await synced.refresh()

    expect(['sea', 'hill', 'lake'].map((id) => getFlag(set, id))).toStrictEqual([true, true, true])
  })

  it('is false for every vault once the identity is deleted, and true again once one is made', async () => {
    let hasIdentity = true
    const { set, synced } = setup(noVaults, () => Promise.resolve(status(hasIdentity)))
    await synced.refresh()

    hasIdentity = false
    await synced.refresh()
    expect(getFlag(set, 'sea')).toBe(false)

    hasIdentity = true
    await synced.refresh()
    expect(getFlag(set, 'sea')).toBe(true)
  })

  it('is false where the sync backend does not answer', async () => {
    const { set, synced } = setup(noVaults, () => Promise.reject(new Error('stopped')))

    await synced.refresh()

    expect(getFlag(set, 'lake')).toBe(false)
  })
})
