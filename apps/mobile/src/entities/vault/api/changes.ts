import { wait } from '@numen/core-client'
import type { VaultChangeEvent } from '@numen/plugin-loader'
import type { MobileClients } from '@/shared/api/clients'

/** How long the page waits before it follows the vault again after the stream ended or failed. */
const RETRY_DELAY_MS = 1000

/** The changes of the vault as the core reports them, until `signal` is aborted. */
export async function* watchVaultChanges(
  vault: MobileClients['vault'],
  signal: AbortSignal,
): AsyncGenerator<VaultChangeEvent> {
  for await (const change of vault.watchVaultChanges({}, { signal })) {
    yield {
      paths: change.paths,
      ...(change.moves.length > 0
        ? { renamed: change.moves.map((move) => ({ from: move.from, to: move.to })) }
        : {}),
    }
  }
}

/** Waits the pause before the stream of the changes is followed again. */
export const waitToFollowAgain = (): Promise<void> => wait(RETRY_DELAY_MS)
