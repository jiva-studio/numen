import { shallowRef, type Ref } from 'vue'
import type { VaultsClient } from '../api/vaults'
import { WORDS as words } from '../words'
import { getErrorMessage, isServerAway } from './vaults'

export interface PendingConfirm {
  readonly vaultId: string
  readonly remoteId: string
  readonly text: string
}

export interface VaultConnectionOptions {
  readonly client: VaultsClient
  readonly error: Ref<string>
  readonly isReachable: Ref<boolean>
  readonly read: () => Promise<void>
  readonly onConnected?: (() => void) | undefined
}

/** Connecting a vault to a cloud vault; when the notes differ it asks first and connects only when confirmed. */
export function createVaultConnection(options: VaultConnectionOptions) {
  const { client, error, isReachable, read, onConnected } = options
  const pendingConfirm = shallowRef<PendingConfirm | null>(null)

  function fail(failure: unknown): void {
    if (isServerAway(failure)) isReachable.value = false
    error.value = getErrorMessage(failure)
  }

  async function connect(request: Parameters<VaultsClient['connectVault']>[0]): Promise<void> {
    try {
      await client.connectVault(request)
      error.value = ''
      pendingConfirm.value = null
      await read()
      onConnected?.()
    } catch (failure) {
      fail(failure)
    }
  }

  async function connectExisting(vaultId: string, remoteId: string): Promise<void> {
    try {
      const { differCount } = await client.getConnectPreview({ vaultId, remoteId })
      error.value = ''
      if (differCount === 0) {
        await connect({ vaultId, mode: 'existing', remoteId })
        return
      }
      pendingConfirm.value = { vaultId, remoteId, text: words.notesDiffer(differCount) }
    } catch (failure) {
      fail(failure)
    }
  }

  async function confirmConnect(): Promise<void> {
    const pending = pendingConfirm.value
    if (pending === null) return
    pendingConfirm.value = null
    await connect({ vaultId: pending.vaultId, mode: 'existing', remoteId: pending.remoteId })
  }

  return {
    state: { pendingConfirm },
    actions: {
      connectExisting,
      confirmConnect,
      cancelConnect: (): void => {
        pendingConfirm.value = null
      },
    },
  }
}
