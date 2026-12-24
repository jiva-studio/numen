import { wait } from '@numen/core-client'
import type { VaultChangeEvent } from '@numen/plugin-host'
import type { MobileClients } from '@/shared/api/clients'

/** How long the page waits before it follows the vault again after the stream ended or failed. */
const RETRY_DELAY_MS = 1000

/**
 * The changes of the vault as the core reports them, until `signal` is aborted. The first message of a stream is given
 * even when it is empty, because the changes made while no stream was open are not sent again. A later message that
 * names nothing is the keepalive the core sends every second and is skipped. A message that asks for the vault to be read
 * again ends with a change that names nothing, after the change it names.
 */
export async function* watchVaultChanges(
  vault: MobileClients['vault'],
  signal: AbortSignal,
): AsyncGenerator<VaultChangeEvent> {
  let isFirst = true
  for await (const change of vault.watchVaultChanges({}, { signal })) {
    const isEmpty = change.paths.length === 0 && change.moves.length === 0
    const isOpening = isFirst
    isFirst = false
    if (!isEmpty) {
      yield {
        paths: change.paths,
        ...(change.moves.length > 0
          ? { renamed: change.moves.map((move) => ({ from: move.from, to: move.to })) }
          : {}),
      }
    }
    if (change.isReloadRequired || (isEmpty && isOpening)) yield { paths: [] }
  }
}

/** Waits the pause before the stream of the changes is followed again. */
export const waitToFollowAgain = (): Promise<void> => wait(RETRY_DELAY_MS)
