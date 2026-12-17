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

/** The vaults of the phone, the one it shows, and the calls that open another. A failure is the text to show. */
export interface VaultApi {
  getOpenVault(): Promise<Result<Vault, string>>
  listVaults(): Promise<Result<readonly Vault[], string>>
  /** The synced vaults of the identity that are not on the phone; none while Numen Sync is not connected. */
  listSyncedVaults(): Promise<Result<readonly SyncedVault[], string>>
  openVault(id: string): Promise<Result<undefined, string>>
  /** Makes an empty vault in a new folder of the phone and returns its id. */
  createVault(name: string): Promise<Result<string, string>>
  /** Makes a vault in a new folder of the phone, connects it to the synced vault and returns its id. */
  createSyncedVault(vault: SyncedVault): Promise<Result<string, string>>
}

const HUES: readonly Hue[] = [1, 2, 3, 4, 5, 6, 7, 8]

/** The avatar a vault is told apart by: the first letter of its name, on a hue that its id picks. */
export function getVaultAvatar(
  id: string,
  name: string,
): { readonly initial: string; readonly hue: Hue } {
  const sum = [...id].reduce((total, char) => total + (char.codePointAt(0) ?? 0), 0)
  return { initial: [...name.trim()][0]?.toUpperCase() ?? '', hue: HUES[sum % HUES.length] ?? 1 }
}
