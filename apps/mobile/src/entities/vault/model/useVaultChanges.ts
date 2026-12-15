import { onBeforeUnmount } from 'vue'
import { wait } from '@numen/core-client'
import type { VaultChangeEvent } from '@numen/plugin-sdk'
import { reportFailure, runInBackground } from '@numen/ui'

/** Follows the changes of the vault through `signal` until it is aborted. */
export type WatchVaultChanges = (signal: AbortSignal) => AsyncIterable<VaultChangeEvent>

/** How long the page waits before it follows the vault again after the stream ended or failed. */
const RETRY_DELAY_MS = 1000

/**
 * Hands each change of the vault to `onChange` while the component is mounted. A stream the core ends or that fails
 * is followed again after a pause.
 */
export function useVaultChanges(
  watch: WatchVaultChanges,
  onChange: (event: VaultChangeEvent) => void,
): void {
  const following = new AbortController()
  const { signal } = following
  const isStopped = (): boolean => signal.aborted

  const follow = async (): Promise<void> => {
    while (!isStopped()) {
      try {
        for await (const event of watch(signal)) onChange(event)
      } catch {
        if (isStopped()) return
      }
      await wait(RETRY_DELAY_MS)
    }
  }

  runInBackground(follow(), reportFailure)
  onBeforeUnmount(() => following.abort())
}
