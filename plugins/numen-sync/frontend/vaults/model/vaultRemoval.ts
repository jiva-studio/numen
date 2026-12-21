import { shallowRef, type Ref } from 'vue'
import type { DeletionsChoice, VaultsClient } from '../api/vaults'
import type { VaultRow } from './vaultRow'
import { getErrorMessage } from '../../api/failure'

export interface PendingStop {
  readonly vaultId: string
  readonly name: string
}

export interface PendingDelete {
  readonly remoteId: string
  readonly name: string
}

export interface VaultRemovalOptions {
  readonly client: VaultsClient
  readonly error: Ref<string>
  readonly read: () => Promise<void>
}

/**
 * Stopping the sync of a vault and deleting its cloud copy: each is asked first and happens only when confirmed. An answer
 * to the paused removals of a vault given while one for that vault runs does nothing.
 */
export function createVaultRemoval(options: VaultRemovalOptions) {
  const { client, error, read } = options
  const pendingStop = shallowRef<PendingStop | null>(null)
  const pendingDelete = shallowRef<PendingDelete | null>(null)
  const resolving = new Set<string>()

  async function finish(work: () => Promise<void>): Promise<void> {
    try {
      await work()
      error.value = ''
      await read()
    } catch (failure) {
      error.value = getErrorMessage(failure)
    }
  }

  async function resolveDeletions(
    vaultId: string,
    pauseId: string,
    choice: DeletionsChoice,
  ): Promise<void> {
    if (resolving.has(vaultId)) return
    resolving.add(vaultId)
    try {
      await finish(() => client.resolveDeletions({ vaultId, pauseId, choice }))
    } finally {
      resolving.delete(vaultId)
    }
  }

  async function confirmStop(deleteCloudCopy: boolean): Promise<void> {
    const pending = pendingStop.value
    if (pending === null) return
    pendingStop.value = null
    await finish(() => client.stopSyncingVault({ vaultId: pending.vaultId, deleteCloudCopy }))
  }

  async function confirmDelete(): Promise<void> {
    const pending = pendingDelete.value
    if (pending === null) return
    pendingDelete.value = null
    await finish(() => client.deleteCloudVault({ remoteId: pending.remoteId }))
  }

  return {
    state: { pendingStop, pendingDelete },
    actions: {
      askStop: (row: VaultRow): void => {
        pendingStop.value = { vaultId: row.id, name: row.name }
      },
      cancelStop: (): void => {
        pendingStop.value = null
      },
      confirmStop,
      askDelete: (row: VaultRow): void => {
        pendingDelete.value = { remoteId: row.remoteId, name: row.name }
      },
      cancelDelete: (): void => {
        pendingDelete.value = null
      },
      confirmDelete,
      resolveDeletions,
    },
  }
}
