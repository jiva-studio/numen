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

describe('syncVault', () => {
  it('returns already when the target vault is connected, ignoring other vaults', async () => {
    const client = createClient([
      createVault({ id: 'other', state: 'notConnected' }),
      createVault({ id: 'v1', state: 'connected' }),
    ])

    expect(await startSync(client, 'v1')).toStrictEqual({ kind: 'already' })
    expect(client.connectVault).not.toHaveBeenCalled()
  })

  it('asks to choose only when an unconnected remote vault shares the same name', async () => {
    const client = createClient(
      [createVault({ id: 'v1', name: 'Notes', state: 'notConnected' })],
      [
        { remoteId: 'r-conn', name: 'Notes', isConnected: true, sizeBytes: 10 },
        { remoteId: 'r-other', name: 'Other', isConnected: false, sizeBytes: 10 },
        { remoteId: 'r-match', name: 'Notes', isConnected: false, sizeBytes: 10 },
      ],
    )

    expect(await startSync(client, 'v1')).toStrictEqual({
      kind: 'choose',
      remoteId: 'r-match',
      name: 'Notes',
      sizeBytes: 10,
    })
    expect(client.connectVault).not.toHaveBeenCalled()
  })

  it('connects as a new vault when no unconnected remote shares the name or vault is missing', async () => {
    const client = createClient(
      [createVault({ id: 'v1', name: 'Notes', state: 'notConnected' })],
      [
        { remoteId: 'r-conn', name: 'Notes', isConnected: true, sizeBytes: 10 },
        { remoteId: 'r-other', name: 'Other', isConnected: false, sizeBytes: 10 },
      ],
    )

    expect(await startSync(client, 'v1')).toStrictEqual({ kind: 'synced' })
    expect(client.connectVault).toHaveBeenCalledWith({ vaultId: 'v1', mode: 'new' })

    const missing = createClient(
      [],
      [{ remoteId: 'r1', name: 'Notes', isConnected: false, sizeBytes: 0 }],
    )
    expect(await startSync(missing, 'unknown')).toStrictEqual({ kind: 'synced' })
    expect(missing.connectVault).toHaveBeenCalledWith({ vaultId: 'unknown', mode: 'new' })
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
