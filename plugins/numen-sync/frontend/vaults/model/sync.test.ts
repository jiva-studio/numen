import { describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import type { StatusChange, Vault } from '../api/vaults'
import { NO_TRANSFER } from '../../testing/vaultFixture'
import { createSyncState } from './sync'

type GetStatusResponse = StatusChange['status']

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

const createStatus = (patch: Partial<GetStatusResponse> = {}): GetStatusResponse => ({
  hasIdentity: true,
  isSyncChosen: true,
  isReachable: true,
  items: [],
  subscriptionChanges: 0,
  catalogChanges: 0,
  ...patch,
})

const setup = (status = createStatus(), vaults: readonly Vault[] = [createVault()]) => {
  const change = shallowRef<StatusChange | undefined>({ status, vaults })
  return { change, state: createSyncState({ change }) }
}

describe('createSyncState', () => {
  it('is hidden before the status arrives', () => {
    const change = shallowRef<StatusChange | undefined>(undefined)
    const state = createSyncState({ change })

    expect(state.phase.value).toBe('hidden')
    expect(state.rows.value).toStrictEqual([])
  })

  it('is synced when the connected vaults move nothing', () => {
    expect(setup().state.phase.value).toBe('synced')
  })

  it('shows a conflict when a connected vault has conflicts', () => {
    expect(setup(createStatus(), [createVault({ conflictCount: 2 })]).state.phase.value).toBe(
      'conflict',
    )
  })

  it('shows a problem, not synced, when the status of a connected vault cannot be read', () => {
    const { state } = setup(createStatus(), [
      createVault({ name: 'Garden' }),
      createVault({ id: 'v2', name: 'Recipes', problem: 'The vault folder cannot be read.' }),
    ])

    expect(state.phase.value).toBe('conflict')
  })

  it('shows a problem and the row of a vault whose link cannot be read', () => {
    const { state } = setup(createStatus({ isSyncChosen: false }), [
      createVault({
        name: 'Recipes',
        state: 'notConnected',
        problem: 'The link of the vault cannot be read.',
      }),
    ])

    expect(state.phase.value).toBe('conflict')
    expect(state.rows.value.map((row) => [row.name, row.facts])).toEqual([
      ['Recipes', ['The link of the vault cannot be read.']],
    ])
  })

  it('shows a pause when a connected vault holds back deletions', () => {
    const pausedDeletions = { id: 'p1', count: 5, tracked: 9, direction: 'send' } as const
    const { state } = setup(createStatus(), [createVault({ conflictCount: 1, pausedDeletions })])

    expect(state.phase.value).toBe('paused')
  })

  it('is not syncing while an error stops the sync, even with conflicts and a server away', () => {
    const items = [{ key: 'not-syncing', text: 'This device was revoked' }]
    const { state } = setup(createStatus({ isReachable: false, items }), [
      createVault({ conflictCount: 1 }),
    ])

    expect(state.phase.value).toBe('notSyncing')
    expect(state.reason.value).toBe('This device was revoked')
  })

  it('is hidden while the device has no identity', () => {
    expect(setup(createStatus({ hasIdentity: false })).state.phase.value).toBe('hidden')
  })

  it('is hidden while Numen Sync is not chosen and no vault is synced', () => {
    const { state } = setup(createStatus({ isSyncChosen: false, isReachable: false }), [])

    expect(state.phase.value).toBe('hidden')
  })

  it('shows waiting while the server does not answer, and synced again once it answers', () => {
    const { change, state } = setup(createStatus({ isReachable: false }))
    expect(state.phase.value).toBe('waiting')

    change.value = { status: createStatus(), vaults: [createVault()] }

    expect(state.phase.value).toBe('synced')
  })

  it('follows the rows of the connected vaults, and clears them without an identity', () => {
    const vaults = [
      createVault({ id: 'a', syncing: true, syncedBytes: 50, totalBytes: 100 }),
      createVault({ id: 'b', state: 'notConnected' }),
    ]
    const { change, state } = setup(createStatus(), vaults)
    expect(state.phase.value).toBe('syncing')
    expect(state.rows.value.map((row) => row.id)).toStrictEqual(['a'])

    change.value = { status: createStatus({ hasIdentity: false }), vaults }

    expect(state.rows.value).toStrictEqual([])
  })
})

describe('the vault the window shows while it does not sync', () => {
  const NOTES = { id: 'v1', name: 'Notes' }

  const startWith = (status: GetStatusResponse, connected: readonly Vault[]) => {
    const { change, state } = setup(status, connected)
    state.currentVault.set(NOTES)
    return { change, state }
  }

  it('is the vault the window shows where Numen Sync is chosen and the vault does not sync', () => {
    const { state } = startWith(createStatus(), [createVault({ id: 'v2', name: 'Work' })])

    expect(state.currentVault.unsynced.value).toStrictEqual(NOTES)
  })

  it('is none once the vault syncs', () => {
    const { change, state } = startWith(createStatus(), [])

    change.value = { status: createStatus(), vaults: [createVault()] }

    expect(state.currentVault.unsynced.value).toBeNull()
  })

  it('follows the vault the window shows', () => {
    const { state } = startWith(createStatus(), [createVault()])
    expect(state.currentVault.unsynced.value).toBeNull()

    state.currentVault.set({ id: 'v2', name: 'Work' })

    expect(state.currentVault.unsynced.value).toStrictEqual({ id: 'v2', name: 'Work' })
    state.currentVault.set(null)
    expect(state.currentVault.unsynced.value).toBeNull()
  })

  it.each([
    ['Numen Sync is not chosen on this device', createStatus({ isSyncChosen: false })],
    ['the device has no identity', createStatus({ hasIdentity: false, isSyncChosen: false })],
  ])('is none while %s', (_case, status) => {
    const { state } = startWith(status, [])

    expect(state.currentVault.unsynced.value).toBeNull()
  })
})

describe('answers to removals that wait', () => {
  it('passes the answer to the action that was set', () => {
    const { state } = setup()
    const answers: string[][] = []
    state.setResolveAction((vaultId, pauseId, choice) => {
      answers.push([vaultId, pauseId, choice])
      return Promise.resolve()
    })

    state.resolveDeletions('v1', 'p1', 'keep')

    expect(answers).toStrictEqual([['v1', 'p1', 'keep']])
  })
})

describe('createSyncState while the Sync key rotates', () => {
  const updatingKey = { key: 'updating-key', text: 'Updating Sync key' }

  it('says the Sync key is updating, not synced or syncing', () => {
    const { state } = setup(createStatus({ items: [updatingKey] }), [
      createVault({ syncing: true }),
    ])

    expect(state.phase.value).toBe('updatingKey')
  })

  it('still says the sync stopped when an error stops it', () => {
    const { state } = setup(
      createStatus({
        items: [updatingKey, { key: 'not-syncing', text: 'This device was revoked' }],
      }),
    )

    expect(state.phase.value).toBe('notSyncing')
  })
})
