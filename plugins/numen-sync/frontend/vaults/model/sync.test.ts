import { describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import type { StatusChange, SyncPhase, Vault } from '../api/vaults'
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
  stopReason: '',
  subscriptionChanges: 0,
  catalogChanges: 0,
  ...patch,
})

const setup = (
  status = createStatus(),
  vaults: readonly Vault[] = [createVault()],
  phase: SyncPhase = 'synced',
) => {
  const change = shallowRef<StatusChange | undefined>({ status, phase, vaults })
  return { change, state: createSyncState({ change }) }
}

describe('createSyncState', () => {
  it('shows no phase and no row before the status arrives', () => {
    const change = shallowRef<StatusChange | undefined>(undefined)
    const state = createSyncState({ change })

    expect(state.phase.value).toBe('none')
    expect(state.reason.value).toBe('')
    expect(state.rows.value).toStrictEqual([])
  })

  it('shows the phase the backend gives all the vaults, and follows it', () => {
    const { change, state } = setup(createStatus(), [createVault()], 'updatingKey')
    expect(state.phase.value).toBe('updatingKey')

    change.value = { status: createStatus(), phase: 'synced', vaults: [createVault()] }

    expect(state.phase.value).toBe('synced')
  })

  it('names the error that stops the sync', () => {
    const { state } = setup(
      createStatus({
        stopReason: 'health.vaultSyncPaused',
        stopReasonParams: { vault: 'Recipes', count: '6', total: '10' },
      }),
      [createVault({ phase: 'notSyncing' })],
      'notSyncing',
    )

    expect(state.phase.value).toBe('notSyncing')
    expect(state.reason.value).toBe('Sync of «Recipes» is paused: 6 of 10 files are removed')
  })

  it('shows the row of a vault whose link cannot be read', () => {
    const { state } = setup(
      createStatus({ isSyncChosen: false }),
      [
        createVault({
          name: 'Recipes',
          state: 'notConnected',
          phase: 'conflict',
          problem: 'The link of the vault cannot be read.',
        }),
      ],
      'conflict',
    )

    expect(state.rows.value.map((row) => [row.name, row.facts])).toEqual([
      ['Recipes', ['The link of the vault cannot be read.']],
    ])
  })

  it('follows the rows of the connected vaults, and clears them without an identity', () => {
    const vaults = [
      createVault({ id: 'a', phase: 'syncing', syncedBytes: 50, totalBytes: 100 }),
      createVault({ id: 'b', state: 'notConnected', phase: 'none' }),
    ]
    const { change, state } = setup(createStatus(), vaults, 'syncing')
    expect(state.rows.value.map((row) => row.id)).toStrictEqual(['a'])

    change.value = { status: createStatus({ hasIdentity: false }), phase: 'none', vaults }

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

    change.value = { status: createStatus(), phase: 'synced', vaults: [createVault()] }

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
