/**
 * The JSON messages of the Numen Sync plugin, as its backend writes them (plugins/numen-sync/backend/api/api.go).
 */

/** The phase of the sync of a vault, or of all the vaults of the phone. */
type WirePhase = 'none' | 'notSyncing' | 'waiting' | 'updatingKey' | 'paused' | 'conflict' | 'syncing' | 'synced'

/** The vault of the phone, as WatchStatus lists it. */
export interface WireVault {
  readonly id: string
  readonly name: string
  readonly path: string
  readonly state: 'notConnected' | 'connected' | 'copy' | 'received'
  readonly phase: WirePhase
  readonly lastSyncedAt: string
  readonly conflictCount: number
  readonly pausedDeletions: { readonly id: string } | null
  readonly remoteId: string
  readonly problem: string
  readonly failure: string
  readonly failureParams: Readonly<Record<string, string>> | null
}

export const PHONE_VAULT_ID = 'vault-phone'

export const SYNC_SERVICE = 'test.sync.service'

/** A vault of the phone: one that syncs is synced unless `overrides` gives another phase. */
export function createWireVault(overrides: Partial<WireVault> = {}): WireVault {
  return {
    id: PHONE_VAULT_ID,
    name: 'numen',
    path: '/data/user/0/md.numen/files/vault',
    state: 'notConnected',
    phase: overrides.state === 'connected' || overrides.state === 'received' ? 'synced' : 'none',
    lastSyncedAt: '',
    conflictCount: 0,
    pausedDeletions: null,
    remoteId: '',
    problem: '',
    failure: '',
    failureParams: null,
    ...overrides,
  }
}

interface StatusOverrides {
  readonly hasIdentity?: boolean
  readonly isSyncChosen?: boolean
  readonly isReachable?: boolean
  readonly phase?: WirePhase
  readonly stopReason?: string
  readonly params?: Readonly<Record<string, string>>
  readonly vaults?: readonly WireVault[]
}

/** A message of WatchStatus: the status of Numen Sync on the phone and the vaults of the phone. */
export function createStatusChange(overrides: StatusOverrides = {}) {
  return {
    status: {
      hasIdentity: overrides.hasIdentity ?? true,
      isSyncChosen: overrides.isSyncChosen ?? true,
      isReachable: overrides.isReachable ?? true,
      stopReason: overrides.stopReason ?? '',
      params: overrides.params ?? null,
      subscriptionChanges: 0,
      catalogChanges: 0,
    },
    phase: overrides.phase ?? 'synced',
    vaults: overrides.vaults ?? [createWireVault()],
  }
}

/** A synced vault of the account, as ListRemoteVaults lists it. */
export function createRemoteVault(name: string, isConnected = false) {
  return { remoteId: `remote-${name}`, name, isConnected, sizeBytes: 1024 }
}
