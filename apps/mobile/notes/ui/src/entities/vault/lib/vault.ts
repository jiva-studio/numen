import type { Result } from '@numen/result'
import type { Hue } from '@numen/mobile-ui'

/** A vault of the phone: the id it is opened by and the name the person calls it. */
export interface Vault {
  readonly id: string
  readonly name: string
}

/** A synced vault of the identity that is not on the phone yet. */
export interface SyncedVault {
  readonly remoteId: string
  readonly name: string
}

/** The synced vaults of the identity: those not on the phone yet, and the ids of the vaults of the phone that sync. */
export interface SyncedVaults {
  readonly away: readonly SyncedVault[]
  readonly syncingIds: readonly string[]
}

/** The vaults of the phone, the one it shows, and the calls that open another. A failure is the text to show. */
export interface VaultApi {
  getOpenVault(): Promise<Result<Vault, string>>
  listVaults(): Promise<Result<readonly Vault[], string>>
  /** The synced vaults of the identity and the vaults of the phone that sync; none while Numen Sync is not connected. */
  listSyncedVaults(account?: string): Promise<Result<SyncedVaults, string>>
  /** The last list of this account on the current server, if it is still available. */
  getKnownSyncedVaults?(account: string): SyncedVaults | undefined
  clearSyncedVaults?(): void
  openVault(id: string): Promise<Result<undefined, string>>
  /** Makes an empty vault in a new folder of the phone and returns its id. */
  createVault(name: string): Promise<Result<string, string>>
  /** Makes a vault in a new folder of the phone, connects it to the synced vault and returns its id. */
  createSyncedVault(vault: SyncedVault): Promise<Result<string, string>>
  /** Gives a vault of the phone another name. A name another vault has is refused. */
  renameVault(id: string, name: string): Promise<Result<undefined, string>>
  /**
   * Removes a vault from the phone with its folder. Of one that syncs the synced vault stays, offered again as not on the
   * phone; one with changes the cloud does not hold is refused. One that does not sync is deleted for good. The open vault
   * and the last one are refused.
   */
  removeVault(id: string, isSynced: boolean): Promise<Result<undefined, string>>
}

const HUES: readonly Hue[] = [1, 2, 3, 4, 5, 6, 7, 8]

const PICTURE = /\p{Extended_Pictographic}/u

function splitName(name: string): { readonly emoji: string; readonly title: string } {
  const trimmed = name.trim()
  const first = new Intl.Segmenter().segment(trimmed)[Symbol.iterator]().next().value?.segment ?? ''
  if (!PICTURE.test(first)) return { emoji: '', title: trimmed }
  return { emoji: first, title: trimmed.slice(first.length).trim() || trimmed }
}

/** The avatar of a vault: the emoji its name starts with, else the first letter of its name, on a hue picked from its id. */
export function getVaultAvatar(
  id: string,
  name: string,
): { readonly initial: string; readonly hue: Hue } {
  const sum = [...id].reduce((total, char) => total + (char.codePointAt(0) ?? 0), 0)
  const { emoji, title } = splitName(name)
  return {
    initial: emoji || ([...title][0]?.toUpperCase() ?? ''),
    hue: HUES[sum % HUES.length] ?? 1,
  }
}

/** The name of a vault as shown beside its avatar: without the emoji the avatar already shows. */
export function getVaultTitle(name: string): string {
  return splitName(name).title
}
