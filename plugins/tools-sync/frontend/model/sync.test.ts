import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Vault, VaultsClient } from '../api/vaults'
import { NO_TRANSFER } from '../ui/testing/vaultFixture'
import { createSyncState } from './sync'

const createVault = (patch: Partial<Vault> = {}): Vault => ({
  id: 'v1',
  name: 'Notes',
  path: '/vaults/Notes',
  state: 'connected',
  lastSyncedAt: '',
  conflictCount: 0,
  remoteId: 'r1',
  ...NO_TRANSFER,
  problem: '',
  ...patch,
})

type GetStatusResponse = Awaited<ReturnType<VaultsClient['getStatus']>>

const createStatus = (patch: Partial<GetStatusResponse> = {}): GetStatusResponse => ({
  hasIdentity: true,
  isSyncChosen: true,
  isReachable: true,
  items: [],
  ...patch,
})

const createClient = (answer: () => Promise<GetStatusResponse>) => ({
  listVaults: vi.fn<VaultsClient['listVaults']>(() => Promise.resolve({ vaults: [] })),
  getStatus: vi.fn<VaultsClient['getStatus']>(answer),
})

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('createSyncState', () => {
  it('is hidden before it starts', () => {
    const state = createSyncState(createClient(() => Promise.resolve(createStatus())))

    expect(state.phase.value).toBe('hidden')
    expect(state.rows.value).toStrictEqual([])
  })

  it('is syncing until the first status arrives and then synced', async () => {
    let answer: (status: GetStatusResponse) => void = () => undefined
    const client = createClient(
      () =>
        new Promise((resolve) => {
          answer = resolve
        }),
    )
    const state = createSyncState(client)

    state.start()
    expect(state.phase.value).toBe('syncing')
    answer(createStatus())
    await vi.advanceTimersByTimeAsync(0)

    expect(state.phase.value).toBe('synced')
    state.stop()
  })

  it('shows a conflict when a connected vault has conflicts', async () => {
    const client = createClient(() => Promise.resolve(createStatus()))
    client.listVaults.mockResolvedValue({ vaults: [createVault({ conflictCount: 2 })] })
    const state = createSyncState(client)

    state.start()
    await vi.advanceTimersByTimeAsync(0)

    expect(state.phase.value).toBe('conflict')
    state.stop()
  })

  it('shows a problem, not synced, when the status of a connected vault cannot be read', async () => {
    const client = createClient(() => Promise.resolve(createStatus()))
    client.listVaults.mockResolvedValue({
      vaults: [
        createVault({ name: 'Garden' }),
        createVault({ id: 'v2', name: 'Recipes', problem: 'The vault folder cannot be read.' }),
      ],
    })
    const state = createSyncState(client)

    state.start()
    await vi.advanceTimersByTimeAsync(0)

    expect(state.phase.value).toBe('conflict')
    state.stop()
  })

  it('shows a problem and the row of a vault whose link cannot be read', async () => {
    const client = createClient(() => Promise.resolve(createStatus({ isSyncChosen: false })))
    client.listVaults.mockResolvedValue({
      vaults: [
        createVault({
          name: 'Recipes',
          state: 'notConnected',
          problem: 'The link of the vault cannot be read.',
        }),
      ],
    })
    const state = createSyncState(client)

    state.start()
    await vi.advanceTimersByTimeAsync(0)

    expect(state.phase.value).toBe('conflict')
    expect(state.rows.value.map((row) => [row.name, row.facts])).toEqual([
      ['Recipes', ['The link of the vault cannot be read.']],
    ])
    state.stop()
  })

  it('shows a pause when a connected vault holds back deletions', async () => {
    const client = createClient(() => Promise.resolve(createStatus()))
    const pausedDeletions = { id: 'p1', count: 5, tracked: 9, direction: 'send' } as const
    client.listVaults.mockResolvedValue({
      vaults: [createVault({ conflictCount: 1, pausedDeletions })],
    })
    const state = createSyncState(client)

    state.start()
    await vi.advanceTimersByTimeAsync(0)

    expect(state.phase.value).toBe('paused')
    state.stop()
  })

  it('is hidden while the device has no identity', async () => {
    const state = createSyncState(
      createClient(() => Promise.resolve(createStatus({ hasIdentity: false }))),
    )

    state.start()
    await vi.advanceTimersByTimeAsync(0)

    expect(state.phase.value).toBe('hidden')
    state.stop()
  })

  it('is hidden while Numen Sync is not chosen and no vault is synced', async () => {
    const state = createSyncState(
      createClient(() =>
        Promise.resolve(createStatus({ isSyncChosen: false, isReachable: false })),
      ),
    )

    state.start()
    await vi.advanceTimersByTimeAsync(0)

    expect(state.phase.value).toBe('hidden')
    state.stop()
  })

  it('asks for the status every 10 seconds', async () => {
    const client = createClient(() => Promise.resolve(createStatus()))
    const state = createSyncState(client)

    state.start()
    await vi.advanceTimersByTimeAsync(0)
    expect(client.getStatus).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(9999)
    expect(client.getStatus).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(client.getStatus).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(10_000)

    expect(client.getStatus).toHaveBeenCalledTimes(3)
    state.stop()
  })

  it('is hidden again when the identity is removed and shown again when it is restored', async () => {
    let hasIdentity = true
    const state = createSyncState(
      createClient(() => Promise.resolve(createStatus({ hasIdentity }))),
    )
    state.start()
    await vi.advanceTimersByTimeAsync(0)
    expect(state.phase.value).toBe('synced')

    hasIdentity = false
    await vi.advanceTimersByTimeAsync(10_000)
    expect(state.phase.value).toBe('hidden')
    hasIdentity = true
    await vi.advanceTimersByTimeAsync(10_000)

    expect(state.phase.value).toBe('synced')
    state.stop()
  })

  it('asks no more after it stops', async () => {
    const client = createClient(() => Promise.resolve(createStatus()))
    const state = createSyncState(client)
    state.start()
    await vi.advanceTimersByTimeAsync(0)

    state.stop()
    await vi.advanceTimersByTimeAsync(60_000)

    expect(client.getStatus).toHaveBeenCalledTimes(1)
  })
})

describe('createSyncState when the server does not answer', () => {
  it('shows waiting, like the rows of the vaults, and synced again once it answers', async () => {
    let status = createStatus({ isReachable: false })
    const state = createSyncState(
      createClient(() => Promise.resolve(status)),
      { pollEveryMs: 1000 },
    )

    state.start()
    await vi.advanceTimersByTimeAsync(0)
    expect(state.phase.value).toBe('waiting')

    status = createStatus()
    await vi.advanceTimersByTimeAsync(1000)
    expect(state.phase.value).toBe('synced')
    state.stop()
  })
})

describe('createSyncState when the status cannot be read', () => {
  it('stops showing the spinner, and shows the state again once the status can be read', async () => {
    let isFailing = true
    const state = createSyncState(
      createClient(() =>
        isFailing ? Promise.reject(new Error('internal')) : Promise.resolve(createStatus()),
      ),
      { pollEveryMs: 1000 },
    )

    state.start()
    await vi.advanceTimersByTimeAsync(0)
    expect(state.phase.value).toBe('hidden')

    isFailing = false
    await vi.advanceTimersByTimeAsync(1000)
    expect(state.phase.value).toBe('synced')
    state.stop()
  })

  it('tracks connected rows, clears them on missing identity or error, and does not reschedule if stopped mid-poll', async () => {
    let status = createStatus()
    let fail = false
    const client = createClient(() =>
      fail ? Promise.reject(new Error('down')) : Promise.resolve(status),
    )
    client.listVaults.mockResolvedValue({
      vaults: [
        createVault({
          id: 'a',
          state: 'connected',
          syncing: true,
          syncedBytes: 50,
          totalBytes: 100,
        }),
        createVault({ id: 'b', state: 'notConnected', syncing: false }),
      ],
    })
    const state = createSyncState(client, { pollEveryMs: 1000 })

    state.start()
    await vi.advanceTimersByTimeAsync(0)
    expect(state.phase.value).toBe('syncing')
    expect(state.rows.value.map((r) => r.id)).toStrictEqual(['a'])

    status = createStatus({ hasIdentity: false })
    await vi.advanceTimersByTimeAsync(1000)
    expect(state.rows.value).toStrictEqual([])

    status = createStatus()
    await vi.advanceTimersByTimeAsync(1000)
    expect(state.rows.value).toHaveLength(1)

    fail = true
    await vi.advanceTimersByTimeAsync(1000)
    expect(state.rows.value).toStrictEqual([])
    state.stop()

    let finish!: (s: GetStatusResponse) => void
    const deferredClient = createClient(() => new Promise((resolve) => (finish = resolve)))
    const state2 = createSyncState(deferredClient, { pollEveryMs: 1000 })
    state2.start()
    state2.stop()
    finish(createStatus())
    await vi.advanceTimersByTimeAsync(5000)
    expect(deferredClient.getStatus).toHaveBeenCalledTimes(1)
  })
})

describe('the vault the window shows while it does not sync', () => {
  const NOTES = { id: 'v1', name: 'Notes' }

  const startWith = async (status: GetStatusResponse, connected: readonly Vault[]) => {
    const client = createClient(() => Promise.resolve(status))
    client.listVaults.mockResolvedValue({ vaults: connected })
    const state = createSyncState(client)
    state.currentVault.set(NOTES)
    state.start()
    await vi.advanceTimersByTimeAsync(0)
    return { client, state }
  }

  it('is the vault the window shows where Numen Sync is chosen and the vault does not sync', async () => {
    const { state } = await startWith(createStatus(), [createVault({ id: 'v2', name: 'Work' })])

    expect(state.currentVault.unsynced.value).toStrictEqual(NOTES)
    state.stop()
  })

  it('is none once the vault syncs', async () => {
    const { client, state } = await startWith(createStatus(), [])
    client.listVaults.mockResolvedValue({ vaults: [createVault()] })

    await state.refresh()

    expect(state.currentVault.unsynced.value).toBeNull()
    state.stop()
  })

  it('follows the vault the window shows', async () => {
    const { state } = await startWith(createStatus(), [createVault()])
    expect(state.currentVault.unsynced.value).toBeNull()

    state.currentVault.set({ id: 'v2', name: 'Work' })

    expect(state.currentVault.unsynced.value).toStrictEqual({ id: 'v2', name: 'Work' })
    state.currentVault.set(null)
    expect(state.currentVault.unsynced.value).toBeNull()
    state.stop()
  })

  it.each([
    ['Numen Sync is not chosen on this device', createStatus({ isSyncChosen: false })],
    ['the device has no identity', createStatus({ hasIdentity: false, isSyncChosen: false })],
  ])('is none while %s', async (_case, status) => {
    const { state } = await startWith(status, [])

    expect(state.currentVault.unsynced.value).toBeNull()
    state.stop()
  })
})
