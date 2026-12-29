import { describe, expect, it, vi } from 'vitest'
import { nextTick, shallowRef } from 'vue'
import { createMockVaultsHost } from '@numen/plugin-sdk/testing'
import type { StatusChange, Vault } from '../api/vaults'
import { NO_TRANSFER } from '../../testing/vaultFixture'
import { followCatalogChanges } from './catalogChanges'

const answer = (catalogChanges: number): StatusChange => ({
  status: {
    hasIdentity: true,
    isSyncChosen: true,
    isReachable: true,
    stopReason: '',
    subscriptionChanges: 0,
    catalogChanges,
  },
  phase: 'synced',
  vaults: [],
})

const createVault = (patch: Partial<Vault>): Vault => ({
  id: 'v1',
  name: 'Herbarium',
  path: '/vaults/Herbarium',
  state: 'notConnected',
  lastSyncedAt: '',
  conflictCount: 0,
  remoteId: '',
  ...NO_TRANSFER,
  problem: '',
  ...patch,
})

const setup = () => {
  const change = shallowRef<StatusChange | undefined>(undefined)
  const vaults = createMockVaultsHost()
  const onFailure = vi.fn<(failure: unknown) => void>()
  const stop = followCatalogChanges({ store: { change }, vaults, onFailure })
  return { change, vaults, onFailure, stop }
}

describe('the cloud vaults of the window on a change of the catalog', () => {
  it('are not read again when the first status arrives', async () => {
    const { change, vaults } = setup()

    change.value = answer(2)
    await nextTick()

    expect(vaults.countCloudRefreshes()).toBe(0)
  })

  it('are read again each time the status counts another change of the catalog', async () => {
    const { change, vaults } = setup()
    change.value = answer(2)
    await nextTick()

    change.value = answer(3)
    await nextTick()
    change.value = { ...answer(3), vaults: [] }
    await nextTick()
    change.value = answer(4)
    await nextTick()

    expect(vaults.countCloudRefreshes()).toBe(2)
  })

  it('are read again once Numen Sync is chosen on this device', async () => {
    const { change, vaults } = setup()
    change.value = { ...answer(0), status: { ...answer(0).status, isSyncChosen: false } }
    await nextTick()

    change.value = answer(0)
    await nextTick()

    expect(vaults.countCloudRefreshes()).toBe(1)
  })

  it('refresh the cloud vaults when the identity is removed and the count resets to zero', async () => {
    const { change, vaults } = setup()
    change.value = answer(5)
    await nextTick()

    change.value = { ...answer(0), status: { ...answer(0).status, hasIdentity: false } }
    await nextTick()

    expect(vaults.countCloudRefreshes()).toBe(1)
  })

  it('refresh the cloud vaults when this device starts or stops syncing a vault', async () => {
    const { change, vaults } = setup()
    change.value = answer(1)
    await nextTick()

    change.value = { ...answer(1), vaults: [createVault({ state: 'connected', remoteId: 'aa11' })] }
    await nextTick()
    change.value = { ...answer(1), vaults: [createVault({ state: 'notConnected', remoteId: '' })] }
    await nextTick()

    expect(vaults.countCloudRefreshes()).toBe(2)
  })

  it('are no longer followed once stopped', async () => {
    const { change, vaults, stop } = setup()
    change.value = answer(1)
    await nextTick()

    stop()
    change.value = answer(2)
    await nextTick()

    expect(vaults.countCloudRefreshes()).toBe(0)
  })
})
