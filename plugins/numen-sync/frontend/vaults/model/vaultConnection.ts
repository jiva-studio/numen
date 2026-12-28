import { shallowRef, type Ref } from 'vue'
import type { VaultsClient } from '../api/vaults'
import { t } from '../../lib/t'
import { getErrorMessage, isServerAway } from '../../api/failure'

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

/**
 * Connecting a vault to a cloud vault; when the notes differ it asks first and connects only when confirmed. A preview or
 * a connection asked while one runs does nothing.
 */
export function createVaultConnection(options: VaultConnectionOptions) {
  const { client, error, isReachable, read, onConnected } = options
  const pendingConfirm = shallowRef<PendingConfirm | null>(null)
  let isBusy = false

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

  async function runAlone(work: () => Promise<void>): Promise<void> {
    if (isBusy) return
    isBusy = true
    try {
      await work()
    } finally {
      isBusy = false
    }
  }

  async function readConnectPreview(vaultId: string, remoteId: string): Promise<void> {
    try {
      const { differCount } = await client.getConnectPreview({ vaultId, remoteId })
      error.value = ''
      if (differCount === 0) {
        await connect({ vaultId, mode: 'existing', remoteId })
        return
      }
      pendingConfirm.value = {
        vaultId,
        remoteId,
        get text() {
          return t('sync.notesDiffer', { count: differCount })
        },
      }
    } catch (failure) {
      fail(failure)
    }
  }

  async function confirmPending(): Promise<void> {
    const pending = pendingConfirm.value
    if (pending === null) return
    pendingConfirm.value = null
    await connect({ vaultId: pending.vaultId, mode: 'existing', remoteId: pending.remoteId })
  }

  return {
    pendingConfirm,
    actions: {
      connectExisting: (vaultId: string, remoteId: string): Promise<void> =>
        runAlone(() => readConnectPreview(vaultId, remoteId)),
      confirmConnect: (): Promise<void> => runAlone(confirmPending),
      cancelConnect: (): void => {
        pendingConfirm.value = null
      },
    },
  }
}
