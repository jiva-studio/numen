/** A synced vault of the account, which the vault of the phone can be connected to. */
export interface RemoteVault {
  readonly remoteId: string
  readonly name: string
  readonly isConnected: boolean
}

/** The one state the sync of a vault is shown in, as Numen Sync gives it; `none` is a vault that does not sync. */
export type SyncPhase =
  | 'none'
  | 'notSyncing'
  | 'waiting'
  | 'updatingKey'
  | 'paused'
  | 'conflict'
  | 'syncing'
  | 'synced'

/** The vault of the phone and how it syncs; `lastSyncedAt` is an RFC 3339 time, empty before the first sync.
 * `failure` is why the last pass over it failed, or why its state could not be read, empty when neither did. */
export interface PhoneVault {
  readonly id: string
  readonly state: 'notConnected' | 'connected' | 'copy' | 'received'
  readonly phase: SyncPhase
  readonly lastSyncedAt: string
  readonly failure: string
}

/** How a vault of the phone stands to the synced vaults, and the synced vault it is connected to, empty for none. */
export interface VaultLink {
  readonly state: PhoneVault['state']
  readonly remoteId: string
}

/**
 * The state of Numen Sync on the phone, of the vault the phone shows (`vault`) and of every vault of the phone Numen Sync
 * knows (`vaults`). `stopReason` is the error that stops the sync, empty while none does.
 */
export interface SyncStatus {
  readonly hasIdentity: boolean
  readonly isSyncChosen: boolean
  readonly stopReason: string
  readonly vault: PhoneVault | undefined
  readonly vaults: readonly PhoneVault[]
}

/** How the vault of the phone is connected: to a synced vault of the account, or as a new synced vault. */
export type ConnectRequest =
  | { readonly vaultId: string; readonly mode: 'new' }
  | { readonly vaultId: string; readonly mode: 'existing'; readonly remoteId: string }
