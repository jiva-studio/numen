import type { SelectOptionOptions } from '@numen/plugin-sdk'
import type { VaultsClient } from '../api/vaults'
import { formatCloudSize } from '../lib/cloudSize'
import { WORDS as words } from '../../words'

export const USE_CLOUD_COPY = 'use'
export const SEND_AS_NEW = 'send'

type SyncOutcome =
  | { readonly kind: 'synced' }
  | { readonly kind: 'already' }
  | {
      readonly kind: 'choose'
      readonly remoteId: string
      readonly name: string
      readonly sizeBytes: number
    }

type SyncClient = Pick<VaultsClient, 'listVaults' | 'listRemoteVaults' | 'connectVault'>

/**
 * Starts the sync of a vault. A vault that is synced already needs nothing. A vault with the name of a vault
 * of the identity that no device holds yet waits for the person to choose between the two copies.
 */
export async function startSync(client: SyncClient, vaultId: string): Promise<SyncOutcome> {
  const vault = (await client.listVaults()).vaults.find((one) => one.id === vaultId)
  if (vault?.state === 'connected') return { kind: 'already' }
  const sameName = (await client.listRemoteVaults()).vaults.find(
    (one) => !one.isConnected && one.name === vault?.name,
  )
  if (sameName !== undefined) {
    return {
      kind: 'choose',
      remoteId: sameName.remoteId,
      name: sameName.name,
      sizeBytes: sameName.sizeBytes,
    }
  }
  await client.connectVault({ vaultId, mode: 'new' })
  return { kind: 'synced' }
}

/** Ties a vault to the vault of the identity the person chose, or sends the vault as a new one. */
export async function finishSync(
  client: Pick<VaultsClient, 'connectVault'>,
  vaultId: string,
  remoteId: string,
): Promise<void> {
  await client.connectVault(
    remoteId === '' ? { vaultId, mode: 'new' } : { vaultId, mode: 'existing', remoteId },
  )
}

/** The question of "Sync this vault" when the cloud holds a vault of the same name. */
export const getSyncChoice = (name: string, sizeBytes: number): SelectOptionOptions => ({
  title: words.syncVaultTitle(name),
  options: [
    {
      value: USE_CLOUD_COPY,
      title: words.useCloudCopyOf(formatCloudSize(sizeBytes)),
      icon: 'cloud-download',
    },
    { value: SEND_AS_NEW, title: words.sendAsNew, icon: 'cloud-upload' },
  ],
})
