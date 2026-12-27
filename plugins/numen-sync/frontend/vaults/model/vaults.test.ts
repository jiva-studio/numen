import { afterEach, describe, expect, it, vi } from 'vitest'
import { shallowRef } from 'vue'
import { SERVICE } from '../../api/call'
import { createVaultsClient, type StatusChange, type Vault, type VaultsClient } from '../api/vaults'
import { useVaults } from './vaults'
import { createApi, NOT_STARTED, ReportedError } from '@numen/plugin-sdk'
import { NO_TRANSFER } from '../../testing/vaultFixture'
import { WORDS } from '../../words'

const NOW = new Date('2026-11-23T12:00:00Z')

const createVault = (patch: Partial<Vault> = {}): Vault => ({
  id: 'Test',
  name: 'Test',
  path: '/vaults/Test',
  state: 'notConnected',
  lastSyncedAt: '',
  conflictCount: 0,
  remoteId: '',
  ...NO_TRANSFER,
  problem: '',
  ...patch,
})

const createClient = (vaults: Vault[] = [createVault()]) => {
  const client = {
    listVaults: vi.fn<VaultsClient['listVaults']>(() => Promise.resolve({ vaults })),
    listRemoteVaults: vi.fn<VaultsClient['listRemoteVaults']>(() =>
      Promise.resolve({
        vaults: [
          { remoteId: 'aa11', name: 'Work', isConnected: false, sizeBytes: 3_670_016 },
          { remoteId: 'bb22', name: 'Home', isConnected: true, sizeBytes: 0 },
        ],
      }),
    ),
    getConnectPreview: vi.fn<VaultsClient['getConnectPreview']>(() =>
      Promise.resolve({ differCount: 0 }),
    ),
    resolveDeletions: vi.fn<VaultsClient['resolveDeletions']>(() => Promise.resolve()),
    connectVault: vi.fn<VaultsClient['connectVault']>(() => Promise.resolve()),
    stopSyncingVault: vi.fn<VaultsClient['stopSyncingVault']>(() => Promise.resolve()),
    deleteCloudVault: vi.fn<VaultsClient['deleteCloudVault']>(() => Promise.resolve()),
    getStatus: vi.fn<VaultsClient['getStatus']>(() =>
      Promise.resolve({
        hasIdentity: true,
        isSyncChosen: true,
        isReachable: true,
        stopReason: '',
        subscriptionChanges: 0,
        catalogChanges: 0,
      }),
    ),
  }
  return client
}

const createUnavailableError = (message = 'offline') =>
  Object.assign(new ReportedError(message), { code: 'unavailable' })

const createModel = (client: ReturnType<typeof createClient>) =>
  useVaults({ client, now: () => NOW })

describe('useVaults', () => {
  it('starts with empty state, no error, and reachable identity before loading', () => {
    const model = createModel(createClient())

    expect(model.state.cloudVaults.value).toStrictEqual([])
    expect(model.state.error.value).toBe('')
    expect(model.state.hasIdentity.value).toBe(true)
    expect(model.state.isReachable.value).toBe(true)
  })

  it('lists the vaults that are synced, then the vaults of the cloud that this device does not sync', async () => {
    const client = createClient([
      createVault({ id: 'a', name: 'Plain', state: 'notConnected' }),
      createVault({ id: 'b', name: 'Synced', state: 'connected' }),
      createVault({ id: 'c', name: 'Synced copy', state: 'copy' }),
      createVault({ id: 'd', name: 'Received', state: 'received' }),
    ])
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.status.value).toBe('ready')
    expect(model.state.rows.value.map((row) => row.name)).toStrictEqual(['Synced', 'Work'])
  })

  it('shows a vault whose state could not be read with the problem, and offers it nowhere to sync', async () => {
    const client = createClient([
      createVault({
        id: 'a',
        name: 'Broken',
        state: 'notConnected',
        phase: 'conflict',
        problem: 'read the link: disk I/O error',
      }),
      createVault({ id: 'b', name: 'Synced', state: 'connected' }),
    ])
    const model = createModel(client)

    await model.actions.load()

    const broken = model.state.rows.value.find((row) => row.name === 'Broken')
    expect(broken).toMatchObject({
      tone: 'alarm',
      qualifier: WORDS.stateUnreadable,
      facts: ['read the link: disk I/O error'],
    })
    expect(model.state.rows.value.find((row) => row.name === 'Synced')?.tone).toBe('ok')
    expect(model.state.freeVaults.value.map((vault) => vault.name)).not.toContain('Broken')
  })

  it('says how long ago a synced vault it synced', async () => {
    const client = createClient([
      createVault({ state: 'connected', lastSyncedAt: '2026-11-23T11:55:00Z' }),
    ])
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value.at(0)).toMatchObject({
      status: '',
      tone: 'ok',
      kind: 'ok',
      qualifier: 'Last sync 5 minutes ago',
      canResolve: false,
      facts: ['0 MB in the cloud'],
    })
  })

  it('says how many files stay on demand and the size in the cloud on an idle vault', async () => {
    const client = createClient([
      createVault({
        state: 'connected',
        onDemandFiles: 12,
        onDemandBytes: 524_288_000,
        syncedBytes: 1_048_576,
        totalBytes: 525_336_576,
      }),
    ])
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value.at(0)).toMatchObject({
      status: '',
      kind: 'ok',
      facts: ['12 files on demand', '501 MB in the cloud'],
      isTransferring: false,
    })
  })

  it('says one file on demand in the singular', async () => {
    const client = createClient([
      createVault({ state: 'connected', onDemandFiles: 1, totalBytes: 1_048_576 }),
    ])
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value.at(0)?.facts).toStrictEqual([
      '1 file on demand',
      '1 MB in the cloud',
    ])
  })

  it('says nothing about files on demand when none stay in the cloud', async () => {
    const client = createClient([
      createVault({
        state: 'connected',
        onDemandFiles: 0,
        totalBytes: 1_048_576,
        remoteId: 'bb22',
      }),
    ])
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value.at(0)?.facts.join(' ')).not.toContain('on demand')
  })

  it('leaves the files on demand out of the progress of a syncing vault', async () => {
    const client = createClient([
      createVault({
        state: 'connected',
        phase: 'syncing',
        syncedBytes: 1_000,
        totalBytes: 5_000,
        onDemandBytes: 3_000,
        onDemandFiles: 2,
      }),
    ])
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value.at(0)).toMatchObject({
      tone: 'warning',
      kind: 'syncing',
      canResolve: false,
      progress: 0.5,
      isTransferring: true,
    })
  })

  it('reaches the full progress when everything meant to download is downloaded', async () => {
    const client = createClient([
      createVault({
        state: 'connected',
        phase: 'syncing',
        syncedBytes: 2_000,
        totalBytes: 5_000,
        onDemandBytes: 3_000,
      }),
    ])
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value.at(0)?.progress).toBe(1)
  })

  it('says a minute in the singular and just now for a fresh sync', async () => {
    const client = createClient([
      createVault({ id: 'a', state: 'connected', lastSyncedAt: '2026-11-23T11:59:00Z' }),
      createVault({ id: 'b', state: 'connected', lastSyncedAt: '2026-11-23T11:59:50Z' }),
    ])
    const model = createModel(client)

    await model.actions.load()

    const synced = model.state.rows.value.filter((row) => row.isSynced)
    expect(synced.map((row) => row.qualifier)).toStrictEqual([
      'Last sync a minute ago',
      'Last sync just now',
    ])
  })

  it('shows no sync time for a vault that has not synced yet', async () => {
    const model = createModel(createClient([createVault({ state: 'connected' })]))

    await model.actions.load()

    expect(model.state.rows.value.at(0)?.qualifier).toBe('')
  })

  it('counts the files changed on two devices as a problem', async () => {
    const model = createModel(
      createClient([createVault({ state: 'connected', phase: 'conflict', conflictCount: 2 })]),
    )

    await model.actions.load()

    expect(model.state.rows.value.at(0)).toMatchObject({
      status: 'Needs attention',
      tone: 'alarm',
      kind: 'conflict',
      qualifier: '2 files changed on two devices',
      canResolve: false,
    })
  })

  it('says a vault waits for the connection when the server is unreachable', async () => {
    const client = createClient([createVault({ state: 'connected', phase: 'waiting' })])
    client.getStatus.mockResolvedValue({
      hasIdentity: true,
      isSyncChosen: true,
      isReachable: false,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    })
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value.at(0)).toMatchObject({
      status: 'Connecting…',
      tone: 'warning',
      kind: 'off',
    })
    expect(model.state.canGetFromCloud.value).toBe(false)
  })

  it('shows no vault when the device has no identity', async () => {
    const client = createClient([createVault({ state: 'connected' })])
    client.getStatus.mockResolvedValue({
      hasIdentity: false,
      isSyncChosen: false,
      isReachable: true,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    })
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value).toStrictEqual([])
    expect(model.state.hasIdentity.value).toBe(false)
    expect(client.listVaults).not.toHaveBeenCalled()
  })

  it('keeps the error of a list that cannot be read', async () => {
    const client = createClient()
    client.listVaults.mockRejectedValue(new ReportedError('boom'))
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.status.value).toBe('error')
    expect(model.state.error.value).toBe('boom')
  })

  it('offers the vaults of the identity that this device does not hold', async () => {
    const model = createModel(
      createClient([
        createVault({ id: 'a', state: 'notConnected' }),
        createVault({ id: 'b', state: 'connected' }),
      ]),
    )

    await model.actions.load()

    expect(model.state.cloudVaults.value.map((one) => one.name)).toStrictEqual(['Work'])
    expect(model.state.freeVaults.value.map((one) => one.id)).toStrictEqual(['a'])
    expect(model.state.canGetFromCloud.value).toBe(true)
    expect(model.state.rows.value.at(1)).toMatchObject({
      name: 'Work',
      tone: 'warning',
      kind: 'off',
      qualifier: '',
      isTransferring: false,
      canResolve: false,
      progress: null,
    })
  })

  it('offers nothing when every vault of the identity is on this device', async () => {
    const client = createClient()
    client.listRemoteVaults.mockResolvedValue({
      vaults: [{ remoteId: 'bb22', name: 'Home', isConnected: true, sizeBytes: 0 }],
    })
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.canGetFromCloud.value).toBe(false)
  })

  it('lists the cloud vaults before Numen Sync is chosen when isAskedFor is set', async () => {
    const client = createClient()
    client.getStatus.mockResolvedValue({
      hasIdentity: true,
      isSyncChosen: false,
      isReachable: false,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    })
    const model = useVaults({ client, now: () => NOW, isAskedFor: true })

    await model.actions.load()

    expect(client.listRemoteVaults).toHaveBeenCalledOnce()
    expect(model.state.cloudVaults.value.map((vault) => vault.name)).toStrictEqual(['Work'])
  })

  it('lists no cloud vaults before Numen Sync is chosen when isAskedFor is not set', async () => {
    const client = createClient()
    client.getStatus.mockResolvedValue({
      hasIdentity: true,
      isSyncChosen: false,
      isReachable: false,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    })
    const model = createModel(client)

    await model.actions.load()

    expect(client.listRemoteVaults).not.toHaveBeenCalled()
    expect(model.state.cloudVaults.value).toStrictEqual([])
  })

  it('still lists the vaults and names the reason when the vaults of the identity cannot be read', async () => {
    const client = createClient([createVault({ state: 'connected' })])
    client.listRemoteVaults.mockRejectedValue(new ReportedError('down'))
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value).toHaveLength(1)
    expect(model.state.cloudVaults.value).toStrictEqual([])
    expect(model.state.cloudProblem.value).toBe('The cloud vaults could not be listed: down')
  })

  it('connects a vault to a vault of the identity and reads the vaults again', async () => {
    const client = createClient()
    const model = createModel(client)

    await model.actions.connectExisting('Test', 'aa11')

    expect(client.getConnectPreview).toHaveBeenCalledWith({ vaultId: 'Test', remoteId: 'aa11' })
    expect(client.connectVault).toHaveBeenCalledWith({
      vaultId: 'Test',
      mode: 'existing',
      remoteId: 'aa11',
    })
    expect(client.listVaults).toHaveBeenCalled()
    expect(model.state.error.value).toBe('')
  })

  it('keeps the message of a connection the backend refuses', async () => {
    const client = createClient()
    client.connectVault.mockRejectedValue(new ReportedError('a copy of a connected vault'))
    const model = createModel(client)

    await model.actions.connectExisting('Test', 'aa11')

    expect(model.state.error.value).toBe('a copy of a connected vault')
  })

  describe('connecting to a vault of the identity that holds notes', () => {
    const differ = (count: number) => {
      const client = createClient()
      client.getConnectPreview.mockResolvedValue({ differCount: count })
      return { client, model: createModel(client) }
    }

    it('asks before it connects and keeps the dialog open', async () => {
      const { client, model } = differ(2)

      await model.actions.connectExisting('Test', 'aa11')

      expect(model.state.pendingConfirm.value?.text).toBe(
        '2 notes differ from the vault in the cloud. Get it anyway?',
      )
      expect(client.connectVault).not.toHaveBeenCalled()
    })

    it('says one note in the singular', async () => {
      const { model } = differ(1)

      await model.actions.connectExisting('Test', 'aa11')

      expect(model.state.pendingConfirm.value?.text).toBe(
        '1 note differs from the vault in the cloud. Get it anyway?',
      )
    })

    it('connects once the person confirms', async () => {
      const { client, model } = differ(2)
      await model.actions.connectExisting('Test', 'aa11')

      await model.actions.confirmConnect()

      expect(client.connectVault).toHaveBeenCalledWith({
        vaultId: 'Test',
        mode: 'existing',
        remoteId: 'aa11',
      })
      expect(model.state.pendingConfirm.value).toBeNull()
    })

    it('calls nothing more when the person goes back', async () => {
      const { client, model } = differ(2)
      await model.actions.connectExisting('Test', 'aa11')

      model.actions.cancelConnect()

      expect(model.state.pendingConfirm.value).toBeNull()
      expect(client.connectVault).not.toHaveBeenCalled()
    })

    it('keeps the message of a preview the backend refuses and does not connect', async () => {
      const { client, model } = differ(0)
      client.getConnectPreview.mockRejectedValue(new ReportedError('no preview'))

      await model.actions.connectExisting('Test', 'aa11')

      expect(model.state.error.value).toBe('no preview')
      expect(client.connectVault).not.toHaveBeenCalled()
    })
  })

  it('names the removals that wait for an answer, by the way they go', async () => {
    const client = createClient([
      createVault({
        id: 'a',
        state: 'connected',
        phase: 'paused',
        pausedDeletions: { id: 'p1', count: 5, tracked: 10, direction: 'send' },
      }),
      createVault({
        id: 'b',
        state: 'connected',
        phase: 'paused',
        pausedDeletions: { id: 'p2', count: 3, tracked: 9, direction: 'apply' },
      }),
      createVault({
        id: 'c',
        state: 'connected',
        pausedDeletions: null,
      }),
    ])
    const model = createModel(client)

    await model.actions.load()

    expect(
      model.state.rows.value.map((row) => ({
        status: row.status,
        tone: row.tone,
        kind: row.kind,
        qualifier: row.qualifier,
        canResolve: row.canResolve,
      })),
    ).toStrictEqual([
      {
        status: 'Paused',
        tone: 'warning',
        kind: 'syncing',
        qualifier: '5 of 10 files are removed here',
        canResolve: true,
      },
      {
        status: 'Paused',
        tone: 'warning',
        kind: 'syncing',
        qualifier: '3 of 9 files were removed on another device',
        canResolve: true,
      },
      {
        status: '',
        tone: 'ok',
        kind: 'ok',
        qualifier: '',
        canResolve: false,
      },
      {
        status: 'Not syncing',
        tone: 'warning',
        kind: 'off',
        qualifier: '',
        canResolve: false,
      },
    ])
  })

  it('sends the answer for the removals and reads the vaults again', async () => {
    const client = createClient()
    const model = createModel(client)

    await model.actions.resolveDeletions('Test', 'p1', 'keep')

    expect(client.resolveDeletions).toHaveBeenCalledWith({
      vaultId: 'Test',
      pauseId: 'p1',
      choice: 'keep',
    })
    expect(client.listVaults).toHaveBeenCalled()
  })

  it('asks first, then stops the sync of the vault and lists the vaults again', async () => {
    const client = createClient([createVault({ id: 'a', state: 'connected' })])
    const model = createModel(client)
    await model.actions.load()

    model.actions.askStop(model.state.rows.value[0]!)
    expect(client.stopSyncingVault).not.toHaveBeenCalled()
    await model.actions.confirmStop(false)

    expect(client.stopSyncingVault).toHaveBeenCalledWith({ vaultId: 'a', deleteCloudCopy: false })
    expect(model.state.pendingStop.value).toBeNull()
  })

  it('deletes the cloud copy with the answer, and keeps the vault linked when the server refuses', async () => {
    const client = createClient([createVault({ id: 'a', state: 'connected' })])
    client.stopSyncingVault.mockRejectedValue(new ReportedError('away'))
    const model = createModel(client)
    await model.actions.load()

    model.actions.askStop(model.state.rows.value[0]!)
    await model.actions.confirmStop(true)

    expect(client.stopSyncingVault).toHaveBeenCalledWith({ vaultId: 'a', deleteCloudCopy: true })
    expect(model.state.error.value).toBe('away')
  })

  it('shows the size of a synced vault and of a vault that is not synced here', async () => {
    const client = createClient([createVault({ id: 'a', state: 'connected', remoteId: 'bb22' })])
    const model = createModel(client)

    await model.actions.load()

    expect(model.state.rows.value.map((row) => [row.name, row.facts])).toStrictEqual([
      ['Test', ['0 MB in the cloud']],
      ['Work', ['3.5 MB in the cloud']],
    ])
    expect(model.state.rows.value.map((row) => row.isSynced)).toStrictEqual([true, false])
  })

  it('asks before it deletes the cloud copy of a vault that is not synced here', async () => {
    const client = createClient()
    const model = createModel(client)
    await model.actions.load()

    model.actions.askDelete(model.state.rows.value[0]!)
    expect(client.deleteCloudVault).not.toHaveBeenCalled()
    await model.actions.confirmDelete()

    expect(client.deleteCloudVault).toHaveBeenCalledWith({ remoteId: 'aa11' })
    expect(model.state.pendingDelete.value).toBeNull()
  })

  it('stops nothing when the person cancels', async () => {
    const client = createClient([createVault({ id: 'a', state: 'connected' })])
    const model = createModel(client)
    await model.actions.load()

    model.actions.askStop(model.state.rows.value[0]!)
    model.actions.cancelStop()
    await model.actions.confirmStop(true)

    expect(client.stopSyncingVault).not.toHaveBeenCalled()
  })

  it('keeps the message of an answer the backend refuses', async () => {
    const client = createClient()
    client.resolveDeletions.mockRejectedValue(new ReportedError('refused'))
    const model = createModel(client)

    await model.actions.resolveDeletions('Test', 'p1', 'remove')

    expect(model.state.error.value).toBe('refused')
  })

  it('shows the generic text for an error that is not a message for display', async () => {
    const client = createClient()
    client.resolveDeletions.mockRejectedValue(new Error('rpc failed at 10.0.0.1'))
    const model = createModel(client)

    await model.actions.resolveDeletions('Test', 'p1', 'remove')

    expect(model.state.error.value).not.toContain('10.0.0.1')
    expect(model.state.error.value).not.toBe('')
  })

  it('marks the server unreachable with an empty error on unavailable failures across actions', async () => {
    const client = createClient([createVault({ id: 'a', state: 'connected' })])
    const model = createModel(client)
    await model.actions.load()
    expect(model.state.canGetFromCloud.value).toBe(true)

    client.getConnectPreview.mockRejectedValueOnce(createUnavailableError())
    await model.actions.connectExisting('a', 'aa11')
    expect(model.state.isReachable.value).toBe(false)
    expect(model.state.error.value).toBe('')
    expect(model.state.canGetFromCloud.value).toBe(false)

    await model.actions.load()
    expect(model.state.isReachable.value).toBe(true)

    client.connectVault.mockRejectedValueOnce(createUnavailableError())
    await model.actions.connectExisting('a', 'aa11')
    expect(model.state.isReachable.value).toBe(false)
    expect(model.state.error.value).toBe('')

    await model.actions.load()
    expect(model.state.isReachable.value).toBe(true)

    client.listVaults.mockRejectedValueOnce(createUnavailableError())
    await model.actions.load()
    expect(model.state.isReachable.value).toBe(false)
    expect(model.state.error.value).toBe('')
  })

  it('keeps reachable true on non-unavailable errors during load, preview, and connect', async () => {
    const client = createClient()
    const model = createModel(client)

    client.listVaults.mockRejectedValueOnce(new ReportedError('bad list'))
    await model.actions.load()
    expect(model.state.isReachable.value).toBe(true)
    expect(model.state.error.value).toBe('bad list')

    client.getConnectPreview.mockRejectedValueOnce(new ReportedError('bad preview'))
    await model.actions.connectExisting('Test', 'aa11')
    expect(model.state.isReachable.value).toBe(true)
    expect(model.state.error.value).toBe('bad preview')

    client.connectVault.mockRejectedValueOnce(new ReportedError('bad connect'))
    await model.actions.connectExisting('Test', 'aa11')
    expect(model.state.isReachable.value).toBe(true)
    expect(model.state.error.value).toBe('bad connect')
  })

  it('clears a previous error when load, connect, resolve, stop, or delete succeeds', async () => {
    const client = createClient([createVault({ id: 'a', state: 'connected' })])
    const model = createModel(client)
    const setError = async () => {
      client.resolveDeletions.mockRejectedValueOnce(new ReportedError('prior'))
      await model.actions.resolveDeletions('a', 'p1', 'keep')
      expect(model.state.error.value).toBe('prior')
    }

    await setError()
    await model.actions.load()
    expect(model.state.error.value).toBe('')

    await setError()
    client.getConnectPreview.mockResolvedValueOnce({ differCount: 2 })
    await model.actions.connectExisting('a', 'aa11')
    expect(model.state.error.value).toBe('')

    await setError()
    await model.actions.confirmConnect()
    expect(model.state.error.value).toBe('')

    await setError()
    await model.actions.resolveDeletions('a', 'p1', 'keep')
    expect(model.state.error.value).toBe('')

    await setError()
    model.actions.askStop(model.state.rows.value[0]!)
    await model.actions.confirmStop(false)
    expect(model.state.error.value).toBe('')

    await setError()
    model.actions.askDelete(model.state.rows.value[1]!)
    await model.actions.confirmDelete()
    expect(model.state.error.value).toBe('')
  })

  it('cancels a pending cloud delete and records delete errors', async () => {
    const client = createClient()
    const model = createModel(client)
    await model.actions.load()

    model.actions.askDelete(model.state.rows.value[0]!)
    model.actions.cancelDelete()
    expect(model.state.pendingDelete.value).toBeNull()
    await model.actions.confirmDelete()
    expect(client.deleteCloudVault).not.toHaveBeenCalled()

    client.deleteCloudVault.mockRejectedValueOnce(new ReportedError('cannot delete'))
    model.actions.askDelete(model.state.rows.value[0]!)
    await model.actions.confirmDelete()
    expect(model.state.error.value).toBe('cannot delete')
  })

  it('does nothing when confirming without a pending action', async () => {
    const client = createClient()
    const model = createModel(client)

    await model.actions.confirmStop(false)
    await model.actions.confirmDelete()
    await model.actions.confirmConnect()

    expect(client.stopSyncingVault).not.toHaveBeenCalled()
    expect(client.deleteCloudVault).not.toHaveBeenCalled()
    expect(client.connectVault).not.toHaveBeenCalled()
    expect(model.state.error.value).toBe('')
  })
})

describe('the vaults of the dialog that gets a vault from the cloud while the backend does not run', () => {
  const createStoppedBackend = () => {
    let isRunning = false
    const answers: Record<string, unknown> = {
      GetStatus: {
        hasIdentity: true,
        isSyncChosen: false,
        isReachable: false,
        stopReason: '',
        subscriptionChanges: 0,
        catalogChanges: 0,
      },
      ListVaults: { vaults: [createVault({ id: 'v1', name: 'Recipes', state: 'notConnected' })] },
      ListRemoteVaults: {
        vaults: [{ remoteId: 'aa11', name: 'Work', isConnected: false, sizeBytes: 0 }],
      },
    }
    return createVaultsClient(
      createApi(SERVICE, {
        origin: 'http://window',
        fetch: async (url, init) => {
          if (!isRunning && new Headers(init?.headers).get('Numen-Start-Plugin') === 'never') {
            return Response.json({ code: NOT_STARTED, message: 'not running' }, { status: 503 })
          }
          isRunning = true
          return Response.json(answers[String(url).split('/').at(-1) ?? ''])
        },
      }),
    )
  }

  it('offers the vaults of this device as the destination of a cloud vault', async () => {
    const model = useVaults({ client: createStoppedBackend(), now: () => NOW, isAskedFor: true })

    await model.actions.load()

    expect(model.state.cloudVaults.value.map((vault) => vault.name)).toStrictEqual(['Work'])
    expect(model.state.freeVaults.value.map((vault) => vault.name)).toStrictEqual(['Recipes'])
  })
})

describe('useVaults with the status store of the window', () => {
  const createStore = () => ({
    change: shallowRef<StatusChange | undefined>(undefined),
    refresh: vi.fn<() => void>(),
  })

  it('follows the vaults the store sends without asking the backend again', async () => {
    const client = createClient([createVault({ id: 'a', state: 'connected' })])
    const store = createStore()
    const model = useVaults({ client, now: () => NOW, store })
    const stop = model.actions.watch()
    await vi.waitFor(() => expect(model.state.status.value).toBe('ready'))
    const reads = client.getStatus.mock.calls.length

    store.change.value = {
      status: {
        hasIdentity: true,
        isSyncChosen: true,
        isReachable: true,
        stopReason: '',
        subscriptionChanges: 0,
        catalogChanges: 0,
      },
      phase: 'synced',
      vaults: [
        createVault({ id: 'a', state: 'connected' }),
        createVault({ id: 'b', state: 'connected' }),
      ],
    }
    await vi.waitFor(() => expect(model.state.rows.value.map((row) => row.id)).toContain('b'))

    expect(client.getStatus.mock.calls.length).toBe(reads)
    stop()
  })

  it('lists the cloud vaults again every 15 seconds while the server stays reachable', async () => {
    vi.useFakeTimers()
    try {
      const client = createClient([createVault({ id: 'a', state: 'connected' })])
      const store = createStore()
      const model = useVaults({ client, now: () => NOW, store })
      const stop = model.actions.watch()
      await vi.advanceTimersByTimeAsync(0)
      client.listRemoteVaults.mockResolvedValue({
        vaults: [{ remoteId: 'cc33', name: 'Recipes', isConnected: false, sizeBytes: 0 }],
      })

      await vi.advanceTimersByTimeAsync(15_000)

      expect(model.state.cloudVaults.value.map((one) => one.name)).toStrictEqual(['Recipes'])
      stop()
      const listings = client.listRemoteVaults.mock.calls.length
      await vi.advanceTimersByTimeAsync(60_000)
      expect(client.listRemoteVaults.mock.calls.length).toBe(listings)
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows the vaults the store sends once the first read failed', async () => {
    const client = createClient([createVault({ id: 'a', state: 'connected' })])
    client.getStatus.mockRejectedValueOnce(new ReportedError('The vaults could not be read.'))
    const store = createStore()
    const model = useVaults({ client, now: () => NOW, store })
    const stop = model.actions.watch()
    await vi.waitFor(() => expect(model.state.status.value).toBe('error'))

    store.change.value = {
      status: {
        hasIdentity: true,
        isSyncChosen: true,
        isReachable: true,
        stopReason: '',
        subscriptionChanges: 0,
        catalogChanges: 0,
      },
      phase: 'synced',
      vaults: [createVault({ id: 'a', state: 'connected' })],
    }

    await vi.waitFor(() => expect(model.state.status.value).toBe('ready'))
    expect(model.state.error.value).toBe('')
    stop()
  })

  it('refreshes the store once the sync of a vault stopped', async () => {
    const client = createClient([createVault({ id: 'a', state: 'connected' })])
    const store = createStore()
    const model = useVaults({ client, now: () => NOW, store })
    await model.actions.load()

    model.actions.askStop(model.state.rows.value[0]!)
    await model.actions.confirmStop(false)

    expect(store.refresh).toHaveBeenCalledTimes(1)
  })
})

describe('useVaults with reads that overlap', () => {
  it('keeps the vault synced when the answer of an older read arrives after a newer one', async () => {
    const client = createClient()
    let answerOld = (): void => undefined
    client.listVaults.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          answerOld = () => resolve({ vaults: [createVault({ state: 'notConnected' })] })
        }),
    )
    client.listVaults.mockResolvedValueOnce({ vaults: [createVault({ state: 'connected' })] })
    const model = createModel(client)

    const old = model.actions.load()
    await model.actions.load()
    answerOld()
    await old

    expect(model.state.rows.value).toHaveLength(2)
    expect(model.state.freeVaults.value).toStrictEqual([])
  })
})

describe('an answer of the vaults given twice before the server answers', () => {
  const holdOnce = <T>(mock: { mockImplementationOnce: (run: () => Promise<T>) => unknown }) => {
    let answer: (value: T) => void = () => undefined
    mock.mockImplementationOnce(
      () =>
        new Promise<T>((resolve) => {
          answer = resolve
        }),
    )
    return (value: T) => answer(value)
  }

  it('asks the preview of a connection once', async () => {
    const client = createClient()
    const answer = holdOnce(client.getConnectPreview)
    const model = createModel(client)

    const first = model.actions.connectExisting('Test', 'aa11')
    const second = model.actions.connectExisting('Test', 'aa11')
    answer({ differCount: 0 })
    await Promise.all([first, second])

    expect(client.getConnectPreview).toHaveBeenCalledTimes(1)
    expect(client.connectVault).toHaveBeenCalledTimes(1)
  })

  it('connects once when the connection is confirmed twice', async () => {
    const client = createClient()
    client.getConnectPreview.mockResolvedValue({ differCount: 2 })
    const model = createModel(client)
    await model.actions.connectExisting('Test', 'aa11')
    const answer = holdOnce(client.connectVault)

    const first = model.actions.confirmConnect()
    const again = model.actions.connectExisting('Test', 'aa11')
    answer(undefined)
    await Promise.all([first, again])

    expect(client.connectVault).toHaveBeenCalledTimes(1)
    expect(client.getConnectPreview).toHaveBeenCalledTimes(1)
  })

  it('answers the paused removals of a vault once', async () => {
    const client = createClient()
    const answer = holdOnce(client.resolveDeletions)
    const model = createModel(client)

    const first = model.actions.resolveDeletions('Test', 'p1', 'remove')
    const second = model.actions.resolveDeletions('Test', 'p1', 'keep')
    answer(undefined)
    await Promise.all([first, second])

    expect(client.resolveDeletions).toHaveBeenCalledTimes(1)
  })
})

describe('useVaults with a change of the store during a read', () => {
  it('shows the cloud vaults of the read', async () => {
    const client = createClient([createVault({ state: 'connected' })])
    const change = shallowRef<StatusChange | undefined>(undefined)
    const model = useVaults({ client, now: () => NOW, store: { change, refresh: vi.fn() } })
    const stop = model.actions.watch()
    await vi.waitFor(() => expect(model.state.status.value).toBe('ready'))
    let answerList = (): void => undefined
    client.listRemoteVaults.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          answerList = () =>
            resolve({
              vaults: [{ remoteId: 'cc33', name: 'Garden', isConnected: false, sizeBytes: 0 }],
            })
        }),
    )
    const reading = model.actions.load()
    await vi.waitFor(() => expect(client.listRemoteVaults).toHaveBeenCalledTimes(2))

    change.value = {
      status: {
        hasIdentity: true,
        isSyncChosen: true,
        isReachable: true,
        stopReason: '',
        subscriptionChanges: 0,
        catalogChanges: 0,
      },
      phase: 'synced',
      vaults: [createVault({ state: 'connected' })],
    }
    await Promise.resolve()
    answerList()
    await reading

    expect(model.state.cloudVaults.value.map((vault) => vault.name)).toStrictEqual(['Garden'])
    stop()
  })
})

describe('useVaults with the status store while the server stays reachable', () => {
  afterEach(() => vi.useRealTimers())

  const REACHABLE: StatusChange = {
    status: {
      hasIdentity: true,
      isSyncChosen: true,
      isReachable: true,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    },
    phase: 'synced',
    vaults: [createVault({ state: 'connected' })],
  }

  const watchStore = async (client: ReturnType<typeof createClient>) => {
    vi.useFakeTimers()
    const change = shallowRef<StatusChange | undefined>(REACHABLE)
    const model = useVaults({ client, now: () => NOW, store: { change, refresh: vi.fn() } })
    const stop = model.actions.watch()
    await vi.advanceTimersByTimeAsync(0)
    return { model, stop }
  }

  it('lists the cloud vaults again after 15 seconds', async () => {
    const client = createClient([createVault({ state: 'connected' })])
    const { model, stop } = await watchStore(client)
    client.listRemoteVaults.mockResolvedValueOnce({
      vaults: [{ remoteId: 'cc33', name: 'Garden', isConnected: false, sizeBytes: 0 }],
    })

    await vi.advanceTimersByTimeAsync(15_000)

    expect(model.state.cloudVaults.value.map((vault) => vault.name)).toStrictEqual(['Garden'])
    stop()
  })

  it('clears the reason of a failed listing once a later listing succeeds', async () => {
    const client = createClient([createVault({ state: 'connected' })])
    client.listRemoteVaults.mockRejectedValueOnce(new ReportedError('down'))
    const { model, stop } = await watchStore(client)
    expect(model.state.cloudProblem.value).toBe('The cloud vaults could not be listed: down')

    await vi.advanceTimersByTimeAsync(15_000)

    expect(model.state.cloudProblem.value).toBe('')
    expect(model.state.cloudVaults.value.map((vault) => vault.name)).toStrictEqual(['Work'])
    stop()
  })

  it('stops listing once the view stops watching', async () => {
    const client = createClient([createVault({ state: 'connected' })])
    const { stop } = await watchStore(client)
    const listings = client.listRemoteVaults.mock.calls.length

    stop()
    await vi.advanceTimersByTimeAsync(60_000)

    expect(client.listRemoteVaults).toHaveBeenCalledTimes(listings)
  })
})
