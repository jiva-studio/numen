import { describe, expect, it } from 'vitest'
import type { RemoteVault, Vault } from '../api/vaults'
import { NO_TRANSFER } from '../../testing/vaultFixture'
import { getCloudRow, getVaultRows, type VaultRow } from './vaultRow'

const NOW = new Date('2026-11-23T12:00:00Z')

const createVault = (patch: Partial<Vault> = {}): Vault => ({
  id: 'v1',
  name: 'Notes',
  path: '/vaults/Notes',
  state: 'connected',
  lastSyncedAt: '',
  conflictCount: 0,
  remoteId: 'aa11',
  ...NO_TRANSFER,
  problem: '',
  ...patch,
})

const getRow = (
  vault: Vault,
  now: Date,
  isReachable: boolean,
  cloud: readonly RemoteVault[],
): VaultRow => {
  const [row] = getVaultRows([vault], now, isReachable, cloud)
  if (row === undefined) throw new Error(`no row for the vault ${vault.name}`)
  return row
}

describe('the row of a synced vault', () => {
  it('says a quiet vault is ok and adds its size in the cloud', () => {
    const row = getRow(createVault(), NOW, true, [
      { remoteId: 'aa11', name: 'Notes', isConnected: true, sizeBytes: 3_670_016 },
    ])
    expect(row).toMatchObject({ kind: 'ok', tone: 'ok', status: '', isTransferring: false })
    expect(row.facts).toStrictEqual(['3.5 MB in the cloud'])
  })

  it('gives a vault the catalog has not listed yet the size its own files take in the cloud', () => {
    const row = getRow(createVault({ totalBytes: 16_384 }), NOW, true, [])
    expect(row.facts).toStrictEqual(['16 KB in the cloud'])
  })

  it('asks the person to resolve paused deletions', () => {
    const row = getRow(
      createVault({ pausedDeletions: { id: 'p1', direction: 'apply', count: 3, tracked: 10 } }),
      NOW,
      true,
      [],
    )
    expect(row).toMatchObject({ kind: 'syncing', status: 'Paused', canResolve: true })
    expect(row.qualifier).toBe('3 of 10 files were removed on another device')
  })

  it('flags conflicts as a problem', () => {
    const row = getRow(createVault({ conflictCount: 2 }), NOW, true, [])
    expect(row).toMatchObject({ kind: 'conflict', tone: 'alarm', status: 'Needs attention' })
    expect(row.qualifier).toBe('2 files changed on two devices')
  })

  it('shows the progress of a vault that syncs now and none when the server is away', () => {
    const syncing = createVault({ syncing: true, syncedBytes: 50, totalBytes: 100 })
    expect(getRow(syncing, NOW, true, [])).toMatchObject({
      kind: 'syncing',
      isTransferring: true,
      progress: 0.5,
    })
    expect(getRow(syncing, NOW, false, [])).toMatchObject({ kind: 'ok', progress: null })
  })
})

describe('getCloudRow', () => {
  it('lists a cloud vault that is not connected as not syncing', () => {
    const row = getCloudRow({ remoteId: 'bb22', name: 'Work', isConnected: false, sizeBytes: 0 })
    expect(row).toMatchObject({ id: 'bb22', kind: 'off', status: 'Not syncing', isSynced: false })
  })
})
