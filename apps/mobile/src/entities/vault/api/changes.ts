import type { VaultChangeEvent } from '@numen/plugin-sdk'
import type { MobileClients } from '@/shared/api/clients'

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
