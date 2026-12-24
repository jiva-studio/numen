import { onBeforeUnmount } from 'vue'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import { waitToFollowAgain } from '@/shared/api/followAgain'

/** Follows the changes of the vault through `signal` until it is aborted. */
export type WatchVaultChanges = (signal: AbortSignal) => AsyncIterable<VaultChangeEvent>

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
      await waitToFollowAgain()
    }
  }

  runInBackground(follow(), reportFailure)
  onBeforeUnmount(() => following.abort())
}
