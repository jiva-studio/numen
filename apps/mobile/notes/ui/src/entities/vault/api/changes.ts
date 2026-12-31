import type { VaultChangeEvent } from '@numen/plugin-host'
import type { MobileClients } from '@/shared/api/clients'
import { shareStream } from '@/shared/api/shareStream'

/**
 * The changes of the vault as the core reports them, until `signal` is aborted. The first message of a stream is given
 * even when it is empty, because the changes made while no stream was open are not sent again. A later message that
 * names nothing is the keepalive the core sends every second and is skipped. A message that asks for the vault to be read
 * again ends with a change that names nothing, after the change it names.
 */
async function* readVaultChanges(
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

/**
 * The changes of the vault for any number of followers over one stream of the core. A follower that comes while the
 * stream is open first gets a change that names nothing, as the first follower does.
 */
export const createVaultWatch = (vault: MobileClients['vault']) =>
  shareStream<VaultChangeEvent, undefined>(
    (signal) => readVaultChanges(vault, signal),
    () => ({ paths: [] }),
  )
