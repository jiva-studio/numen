import { describe, expect, it, vi } from 'vitest'
import type { RemoteVault, Vault, VaultsClient } from '../api/vaults'
import { NO_TRANSFER } from '../../testing/vaultFixture'
import { finishSync, startSync } from './syncVault'

const createVault = (patch: Partial<Vault> = {}): Vault => ({
  id: 'v1',
  name: 'Notes',
  path: '/vaults/Notes',
  state: 'notConnected',
  lastSyncedAt: '',
  conflictCount: 0,
  remoteId: '',
  ...NO_TRANSFER,
  problem: '',
  ...patch,
})

const createClient = (vaults: Vault[], remote: RemoteVault[] = []) => ({
  listVaults: vi.fn<VaultsClient['listVaults']>(() => Promise.resolve({ vaults })),
  listRemoteVaults: vi.fn<VaultsClient['listRemoteVaults']>(() =>
    Promise.resolve({ vaults: remote }),
  ),
  connectVault: vi.fn<VaultsClient['connectVault']>(() => Promise.resolve()),
})

const hasPlan = (): Promise<boolean> => Promise.resolve(true)

describe('syncVault', () => {
  it('returns already when the target vault is connected, ignoring other vaults', async () => {
    const client = createClient([
      createVault({ id: 'other', state: 'notConnected' }),
      createVault({ id: 'v1', state: 'connected' }),
    ])

    expect(await startSync(client, 'v1', hasPlan)).toStrictEqual({ kind: 'already' })
    expect(client.connectVault).not.toHaveBeenCalled()
  })

  it('offers every cloud vault no device syncs, the one of the same name first', async () => {
    const client = createClient(
      [createVault({ id: 'v1', name: 'Notes', state: 'notConnected' })],
      [
        { remoteId: 'r-conn', name: 'Notes', isConnected: true, sizeBytes: 10 },
        { remoteId: 'r-other', name: 'Other', isConnected: false, sizeBytes: 20 },
        { remoteId: 'r-match', name: 'Notes', isConnected: false, sizeBytes: 30 },
      ],
    )

    expect(await startSync(client, 'v1', hasPlan)).toStrictEqual({
      kind: 'choose',
      name: 'Notes',
      cloud: [
        { remoteId: 'r-match', name: 'Notes', isConnected: false, sizeBytes: 30 },
        { remoteId: 'r-other', name: 'Other', isConnected: false, sizeBytes: 20 },
      ],
    })
    expect(client.connectVault).not.toHaveBeenCalled()
  })

  it('offers a cloud vault of another name instead of sending the vault as new', async () => {
    const client = createClient(
      [createVault({ id: 'v1', name: 'Test', state: 'notConnected' })],
      [{ remoteId: 'r-phone', name: 'numen', isConnected: false, sizeBytes: 0 }],
    )

    expect(await startSync(client, 'v1', hasPlan)).toStrictEqual({
      kind: 'choose',
      name: 'Test',
      cloud: [{ remoteId: 'r-phone', name: 'numen', isConnected: false, sizeBytes: 0 }],
    })
    expect(client.connectVault).not.toHaveBeenCalled()
  })

  it('connects as a new vault when every cloud vault is synced by a device', async () => {
    const client = createClient(
      [createVault({ id: 'v1', name: 'Notes', state: 'notConnected' })],
      [{ remoteId: 'r-conn', name: 'Notes', isConnected: true, sizeBytes: 10 }],
    )

    expect(await startSync(client, 'v1', hasPlan)).toStrictEqual({ kind: 'synced' })
    expect(client.connectVault).toHaveBeenCalledWith({ vaultId: 'v1', mode: 'new' })
  })

  it('reads the plan after listing the vaults of the identity and sends nothing outside it', async () => {
    const client = createClient(
      [createVault({ id: 'v1', name: 'Notes', state: 'notConnected' })],
      [{ remoteId: 'r-match', name: 'Notes', isConnected: false, sizeBytes: 30 }],
    )
    const canSend = vi.fn(() => {
      expect(client.listRemoteVaults).toHaveBeenCalled()
      return Promise.resolve(false)
    })

    expect(await startSync(client, 'v1', canSend)).toStrictEqual({ kind: 'noPlan' })
    expect(canSend).toHaveBeenCalledOnce()
    expect(client.connectVault).not.toHaveBeenCalled()
  })

  it('leaves a shared vault to the connection, which refuses it, without reading the plan', async () => {
    const client = createClient([createVault({ id: 'v1', name: 'Food', state: 'received' })])
    const canSend = vi.fn(() => Promise.resolve(false))

    expect(await startSync(client, 'v1', canSend)).toStrictEqual({ kind: 'synced' })
    expect(canSend).not.toHaveBeenCalled()
    expect(client.connectVault).toHaveBeenCalledWith({ vaultId: 'v1', mode: 'new' })
  })

  it('finishes sync as new when remoteId is empty and existing otherwise', async () => {
    const client = createClient([])

    await finishSync(client, 'v1', '')
    expect(client.connectVault).toHaveBeenCalledWith({ vaultId: 'v1', mode: 'new' })

    await finishSync(client, 'v1', 'r-42')
    expect(client.connectVault).toHaveBeenCalledWith({
      vaultId: 'v1',
      mode: 'existing',
      remoteId: 'r-42',
    })
  })
})
