import type { SheetSection } from '@numen/mobile-ui'
import { getVaultAvatar, getVaultTitle, type SyncedVault, type Vault } from '@/entities/vault'

/** A choice of the sheet of vaults: a vault of the phone by its id, or a synced vault that is not on the phone. */
export type VaultChoice =
  | { readonly kind: 'phone'; readonly id: string }
  | { readonly kind: 'synced'; readonly vault: SyncedVault }

const SYNCED_PREFIX = 'synced:'

/** The vaults the sheet offers: those of the phone with the open one marked, then those of Numen Sync, when there are any. */
export function getVaultSections(
  vaults: readonly Vault[],
  synced: readonly SyncedVault[],
  openId: string,
  titles: { readonly onPhone: string; readonly inSync: string },
): readonly SheetSection[] {
  const phone: SheetSection = {
    id: 'phone',
    title: titles.onPhone,
    choices: vaults.map((vault) => ({
      id: vault.id,
      name: getVaultTitle(vault.name),
      ...getVaultAvatar(vault.id, vault.name),
      isCurrent: vault.id === openId,
    })),
  }
  if (synced.length === 0) return [phone]
  const away: SheetSection = {
    id: 'synced',
    title: titles.inSync,
    choices: synced.map((vault) => ({
      id: `${SYNCED_PREFIX}${vault.remoteId}`,
      name: getVaultTitle(vault.name),
      ...getVaultAvatar(vault.remoteId, vault.name),
      isAway: true,
    })),
  }
  return [phone, away]
}

/** The vault a choice of the sheet names, and nothing for an id the sheet did not offer. */
export function findVaultChoice(id: string, synced: readonly SyncedVault[]): VaultChoice | null {
  if (!id.startsWith(SYNCED_PREFIX)) return { kind: 'phone', id }
  const remoteId = id.slice(SYNCED_PREFIX.length)
  const vault = synced.find((one) => one.remoteId === remoteId)
  return vault ? { kind: 'synced', vault } : null
}
