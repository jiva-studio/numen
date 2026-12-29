import { asFailure, asValue, type Result } from '@numen/result'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import type { SyncApi } from '../api/syncService'

/**
 * Whether a vault of the phone syncs; a vault another person shares is `received`. `copyId` is the synced vault it was
 * connected to before its sync was turned off on this phone, empty when there is none.
 */
export interface VaultSyncState {
  readonly kind: 'on' | 'off' | 'received'
  readonly copyId: string
}

/** The switch of the sync of one vault of the phone. */
export interface VaultSync {
  getState(vaultId: string): Promise<Result<VaultSyncState, string>>
  /** Connects the vault to the synced vault it had before while the cloud still has it, and to a new one otherwise. */
  enable(vaultId: string): Promise<Result<undefined, string>>
  /** Ends the sync on this phone. The notes stay, and so does the synced vault, which the phone remembers. */
  disable(vaultId: string): Promise<Result<undefined, string>>
}

const getKey = (vaultId: string): string => `numen.vault-copy.${vaultId}`

export function createVaultSync(
  api: Pick<SyncApi, 'getVaultLink' | 'connectVault' | 'listRemoteVaults' | 'stopSyncingVault'>,
  storage: DevicePreferences,
): VaultSync {
  const readCopy = async (vaultId: string): Promise<string> =>
    (await storage.getItem(getKey(vaultId))) ?? ''

  return {
    async getState(vaultId) {
      const link = await api.getVaultLink(vaultId)
      if (!link.ok) return link
      if (link.value?.state === 'received') return asValue({ kind: 'received', copyId: '' })
      if (link.value?.state === 'connected') return asValue({ kind: 'on', copyId: '' })
      return asValue({ kind: 'off', copyId: await readCopy(vaultId) })
    },

    async enable(vaultId) {
      const copyId = await readCopy(vaultId)
      if (copyId === '') return api.connectVault({ vaultId, mode: 'new' })
      const listed = await api.listRemoteVaults()
      if (!listed.ok) return listed
      const hasCopy = listed.value.some((one) => one.remoteId === copyId && !one.isConnected)
      return api.connectVault(
        hasCopy ? { vaultId, mode: 'existing', remoteId: copyId } : { vaultId, mode: 'new' },
      )
    },

    async disable(vaultId) {
      const link = await api.getVaultLink(vaultId)
      if (!link.ok) return asFailure(link.error)
      const stopped = await api.stopSyncingVault(vaultId)
      if (stopped.ok) await storage.setItem(getKey(vaultId), link.value?.remoteId ?? '')
      return stopped
    },
  }
}
