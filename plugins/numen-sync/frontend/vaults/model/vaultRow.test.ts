import { describe, expect, it } from 'vitest'
import type { RemoteVault, Vault } from '../api/vaults'
import { NO_TRANSFER } from '../../testing/vaultFixture'
import { WORDS as words } from '../../words'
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

const PAUSED_DELETIONS = { id: 'p1', direction: 'apply', count: 3, tracked: 10 } as const

const getRow = (vault: Vault, now: Date, cloud: readonly RemoteVault[]): VaultRow => {
  const [row] = getVaultRows([vault], now, cloud)
  if (row === undefined) throw new Error(`no row for the vault ${vault.name}`)
  return row
}

describe('the row of a synced vault', () => {
  it('says a quiet vault is ok and adds its size in the cloud', () => {
    const row = getRow(createVault(), NOW, [
      { remoteId: 'aa11', name: 'Notes', isConnected: true, sizeBytes: 3_670_016 },
    ])
    expect(row).toMatchObject({
      kind: 'ok',
      tone: 'ok',
      status: '',
      qualifier: '',
      canResolve: false,
      pauseId: '',
      isTransferring: false,
    })
    expect(row.facts).toStrictEqual(['3.5 MB in the cloud'])
  })

  it('gives a vault the catalog has not listed yet the size its own files take in the cloud', () => {
    const row = getRow(createVault({ totalBytes: 16_384 }), NOW, [])
    expect(row.facts).toStrictEqual(['16 KB in the cloud'])
  })

  it('asks the person to resolve paused deletions', () => {
    const row = getRow(createVault({ phase: 'paused', pausedDeletions: PAUSED_DELETIONS }), NOW, [])
    expect(row).toMatchObject({ kind: 'syncing', status: 'Paused', canResolve: true })
    expect(row.qualifier).toBe('3 of 10 files were removed on another device')
  })

  it('flags conflicts as a problem', () => {
    const row = getRow(createVault({ phase: 'conflict', conflictCount: 2 }), NOW, [])
    expect(row).toMatchObject({ kind: 'conflict', tone: 'alarm', status: 'Needs attention' })
    expect(row.qualifier).toBe('2 files changed on two devices')
  })

  it('shows the progress of a vault that syncs now', () => {
    const syncing = createVault({ phase: 'syncing', syncedBytes: 50, totalBytes: 100 })
    expect(getRow(syncing, NOW, [])).toMatchObject({
      kind: 'syncing',
      status: 'Syncing',
      facts: [],
      isTransferring: true,
      progress: 0.5,
    })
  })

  it('leaves the files on demand out of the progress', () => {
    const syncing = { phase: 'syncing', totalBytes: 5_000, onDemandBytes: 3_000 } as const

    expect(getRow(createVault({ ...syncing, syncedBytes: 1_000 }), NOW, []).progress).toBe(0.5)
    expect(getRow(createVault({ ...syncing, syncedBytes: 2_000 }), NOW, []).progress).toBe(1)
  })

  it.each([
    [1, '1 file on demand'],
    [12, '12 files on demand'],
  ])('says that %i files stay on demand, before the size in the cloud', (onDemandFiles, text) => {
    const vault = createVault({ onDemandFiles, totalBytes: 525_336_576 })

    expect(getRow(vault, NOW, [])).toMatchObject({
      status: '',
      kind: 'ok',
      isTransferring: false,
      facts: [text, '501 MB in the cloud'],
    })
  })

  it('shows a vault whose state could not be read with the problem, also when it does not sync', () => {
    const vault = createVault({
      state: 'notConnected',
      phase: 'conflict',
      problem: 'read the link: disk I/O error',
    })

    expect(getRow(vault, NOW, [])).toMatchObject({
      tone: 'alarm',
      qualifier: words.stateUnreadable,
      facts: ['read the link: disk I/O error'],
    })
  })

  it.each([
    ['notSyncing', 'Not syncing', 'off'],
    ['waiting', 'Connecting…', 'off'],
    ['updatingKey', 'Updating Sync key', 'syncing'],
  ] as const)(
    'names the phase %s "%s" and still says when the vault synced',
    (phase, status, kind) => {
      const vault = createVault({ phase, lastSyncedAt: '2026-11-23T11:55:00Z' })

      expect(getRow(vault, NOW, [])).toMatchObject({
        status,
        kind,
        tone: 'warning',
        qualifier: 'Last sync 5 minutes ago',
        isTransferring: false,
      })
    },
  )

  it('names the key only on the vault that waits for it', () => {
    const rows = getVaultRows(
      [createVault({ phase: 'updatingKey' }), createVault({ id: 'v2', name: 'Recipes' })],
      NOW,
      [],
    )

    expect(rows.map((row) => row.status)).toStrictEqual(['Updating Sync key', ''])
  })

  it('still takes the answer for paused deletions while the server is away', () => {
    const vault = createVault({ phase: 'waiting', pausedDeletions: PAUSED_DELETIONS })

    expect(getRow(vault, NOW, [])).toMatchObject({
      status: 'Connecting…',
      qualifier: '3 of 10 files were removed on another device',
      canResolve: true,
      pauseId: 'p1',
    })
  })
})

describe('getCloudRow', () => {
  it('lists a cloud vault that is not connected as not syncing', () => {
    const row = getCloudRow({ remoteId: 'bb22', name: 'Work', isConnected: false, sizeBytes: 0 })
    expect(row).toMatchObject({ id: 'bb22', kind: 'off', status: 'Not syncing', isSynced: false })
  })
})
