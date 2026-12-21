/**
 * The JSON messages of the Numen Sync plugin, as its backend writes them (plugins/numen-sync/backend/api/api.go).
 */

/** The vault of the phone, as WatchStatus lists it. */
export interface WireVault {
  readonly id: string
  readonly name: string
  readonly path: string
  readonly state: 'notConnected' | 'connected' | 'copy' | 'received'
  readonly lastSyncedAt: string
  readonly conflictCount: number
  readonly pausedDeletions: { readonly id: string } | null
  readonly remoteId: string
  readonly syncing: boolean
  readonly problem: string
}

export const PHONE_VAULT_ID = 'vault-phone'

export const SYNC_SERVICE = 'test.sync.service'

export function createWireVault(overrides: Partial<WireVault> = {}): WireVault {
  return {
    id: PHONE_VAULT_ID,
    name: 'numen',
    path: '/data/user/0/md.numen/files/vault',
    state: 'notConnected',
    lastSyncedAt: '',
    conflictCount: 0,
    pausedDeletions: null,
    remoteId: '',
    syncing: false,
    problem: '',
    ...overrides,
  }
}

interface StatusOverrides {
  readonly hasIdentity?: boolean
  readonly isSyncChosen?: boolean
  readonly isReachable?: boolean
  readonly items?: readonly { readonly key: string; readonly text: string }[]
  readonly vaults?: readonly WireVault[]
}

/** A message of WatchStatus: the status of Numen Sync on the phone and the vaults of the phone. */
export function createStatusChange(overrides: StatusOverrides = {}) {
  return {
    status: {
      hasIdentity: overrides.hasIdentity ?? true,
      isSyncChosen: overrides.isSyncChosen ?? true,
      isReachable: overrides.isReachable ?? true,
      items: overrides.items ?? [],
      subscriptionChanges: 0,
      catalogChanges: 0,
    },
    vaults: overrides.vaults ?? [createWireVault()],
  }
}

/** A synced vault of the account, as ListRemoteVaults lists it. */
export function createRemoteVault(name: string, isConnected = false) {
  return { remoteId: `remote-${name}`, name, isConnected, sizeBytes: 1024 }
}
