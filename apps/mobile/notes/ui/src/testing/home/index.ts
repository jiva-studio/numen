/**
 * The phone screen over a core held in memory: two made-up vaults with their notes, files and relations, one vault
 * in Numen Sync, the chats with an agent that answers from a few rules, and the real Plex plugin.
 */
import { createFileApi } from '@/entities/file'
import { createNoteApi } from '@/entities/note'
import { createVaultApi } from '@/entities/vault'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { createStoryCore } from './fixtures/core'

export { CHATS, ask } from './fixtures/chats'
export { useListeningStandIn } from './fixtures/listening'
export { startPlex } from './fixtures/plex'

async function* watchNothing(signal: AbortSignal): AsyncGenerator<VaultChangeEvent> {
  await new Promise((resolve) => signal.addEventListener('abort', resolve))
  yield* []
}

/** The calls the home screen makes, answered by a core in memory that opens with the garden. */
export function createStoryPhone() {
  const core = createStoryCore()
  return {
    clients: core.clients,
    getVault: () => ({ id: core.getVault().id, name: core.getVault().name }),
    notes: createNoteApi(core.clients.notes),
    files: createFileApi(core.clients.files),
    vaults: createVaultApi(core.clients, '/phone'),
    watch: watchNothing,
  }
}
