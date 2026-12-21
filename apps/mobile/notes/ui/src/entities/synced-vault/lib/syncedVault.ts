/** A synced vault of the account, which the vault of the phone can be connected to. */
export interface RemoteVault {
  readonly remoteId: string
  readonly name: string
  readonly isConnected: boolean
}

/** The vault of the phone and how it syncs. */
export interface PhoneVault {
  readonly id: string
  readonly state: 'notConnected' | 'connected' | 'copy' | 'received'
  readonly syncing: boolean
  readonly conflictCount: number
  readonly isPaused: boolean
  readonly problem: string
  /** When the vault last finished a sync, as an RFC 3339 time; empty before its first. */
  readonly lastSyncedAt: string
}

/**
 * The state of Numen Sync on the phone, of the vault the phone shows (`vault`) and of every vault of the phone Numen Sync
 * knows (`vaults`); `items` are the keys of the warnings of sync.
 */
export interface SyncStatus {
  readonly hasIdentity: boolean
  readonly isSyncChosen: boolean
  readonly isReachable: boolean
  readonly items: readonly string[]
  readonly vault: PhoneVault | undefined
  readonly vaults: readonly PhoneVault[]
}

/** How the vault of the phone is connected: to a synced vault of the account, or as a new synced vault. */
export type ConnectRequest =
  | { readonly vaultId: string; readonly mode: 'new' }
  | { readonly vaultId: string; readonly mode: 'existing'; readonly remoteId: string }
