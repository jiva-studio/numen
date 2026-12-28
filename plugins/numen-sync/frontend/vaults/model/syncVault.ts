import type { SelectOptionOptions } from '@numen/plugin-sdk'
import type { RemoteVault, VaultsClient } from '../api/vaults'
import { formatCloudSize } from '../lib/cloudSize'
import { t } from '../../lib/t'

export const SEND_AS_NEW = 'send'

type SyncOutcome =
  | { readonly kind: 'synced' }
  | { readonly kind: 'already' }
  | { readonly kind: 'noPlan' }
  | {
      readonly kind: 'choose'
      readonly name: string
      readonly cloud: readonly RemoteVault[]
    }

type SyncClient = Pick<VaultsClient, 'listVaults' | 'listRemoteVaults' | 'connectVault'>

/**
 * Starts the sync of a vault. A vault that is synced already needs nothing. While the identity holds vaults that
 * no device syncs yet, the person picks one of them or sends the vault as a new one; a vault of the same name
 * comes first. Listing the vaults of the identity chooses Numen Sync on this device, so only then does canSend read the
 * plan of the account: outside it nothing is sent. A shared vault is never sent: the connection refuses it whatever the
 * plan.
 */
export async function startSync(
  client: SyncClient,
  vaultId: string,
  canSend: () => Promise<boolean>,
): Promise<SyncOutcome> {
  const vault = (await client.listVaults()).vaults.find((one) => one.id === vaultId)
  if (vault?.state === 'connected') return { kind: 'already' }
  const name = vault?.name ?? ''
  const free = (await client.listRemoteVaults()).vaults.filter((one) => !one.isConnected)
  if (vault?.state !== 'received' && !(await canSend())) return { kind: 'noPlan' }
  if (free.length > 0) {
    const cloud = [
      ...free.filter((one) => one.name === name),
      ...free.filter((one) => one.name !== name),
    ]
    return { kind: 'choose', name, cloud }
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

/** The question of "Sync this vault": a vault of the cloud to use, answered by its id, or a new vault. */
export const getSyncChoice = (
  name: string,
  cloud: readonly RemoteVault[],
): SelectOptionOptions => ({
  get title() {
    return t('sync.title', { name })
  },
  options: [
    ...cloud.map((one) => ({
      value: one.remoteId,
      get title() {
        return t('sync.useCloudVault', { name: one.name, size: formatCloudSize(one.sizeBytes) })
      },
      icon: 'cloud-download',
    })),
    {
      value: SEND_AS_NEW,
      get title() {
        return t('sync.sendAsNew')
      },
      icon: 'cloud-upload',
    },
  ],
})
