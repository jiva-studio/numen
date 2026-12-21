/**
 * The phone screen over a core held in memory: two made-up vaults with their notes, files and relations, one vault
 * in Numen Sync, the chats with an agent that answers from a few rules, and the real Plex plugin.
 */
import { createFileApi } from '@/entities/file'
import type { IdentityApi } from '@/entities/identity'
import { createNoteApi } from '@/entities/note'
import { createVaultApi } from '@/entities/vault'
import { createFileTextApi } from '@/features/file-text'
import { createFileTextClients } from '@/shared/api/clients'
import { createPluginHealthApi } from '@/features/plugin-health'
import { asFailure, asValue } from '@numen/result'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { createStoryCore, type StoryTrouble } from './fixtures/core'

export { CHATS, agent } from './fixtures/chats'
export { COMPUTE_LIMIT, SYNC_FAILURE, type StoryTrouble } from './fixtures/core'
export { useListeningStandIn } from './fixtures/listening'
export { startPlex } from './fixtures/plex'

async function* watchNothing(signal: AbortSignal): AsyncGenerator<VaultChangeEvent> {
  await new Promise((resolve) => signal.addEventListener('abort', resolve))
  yield* []
}

/**
 * The phone already has its identity with its backup, as the vault in Numen Sync implies; making, restoring or backing
 * up one, linking a device, listing or revoking devices, or deleting the identity, is refused.
 */
const IDENTITY: IdentityApi = {
  getIdentity: () =>
    Promise.resolve(
      asValue({
        accountFingerprint: 'story-account',
        deviceFingerprint: 'story-phone',
        isBackedUp: true,
      }),
    ),
  generateWords: () => Promise.resolve(asFailure('not in the story')),
  createIdentity: () => Promise.resolve(asFailure('not in the story')),
  startRestore: () => Promise.resolve(asFailure('not in the story')),
  delete: () => Promise.resolve(asFailure('not in the story')),
  backup: {
    getWords: () => Promise.resolve(asFailure('not in the story')),
    confirmWords: () => Promise.resolve(asFailure('not in the story')),
  },
  link: {
    showCode: () => Promise.resolve(asFailure('not in the story')),
    readCode: () => Promise.resolve(asFailure('not in the story')),
    getLink: () => Promise.resolve(asFailure('not in the story')),
    decide: () => Promise.resolve(asFailure('not in the story')),
    confirmJoin: () => Promise.resolve(asFailure('not in the story')),
    cancel: () => Promise.resolve(asFailure('not in the story')),
  },
  devices: {
    list: () => Promise.resolve(asFailure('not in the story')),
    revoke: () => Promise.resolve(asFailure('not in the story')),
  },
}

/** The calls the home screen makes, answered by a core in memory that opens with the garden and has the trouble. */
export function createStoryPhone(trouble: StoryTrouble = {}) {
  const core = createStoryCore(trouble)
  return {
    clients: core.clients,
    getVault: () => ({ id: core.getVault().id, name: core.getVault().name }),
    getEntries: () => core.getVault().entries,
    notes: createNoteApi(core.clients.notes),
    files: {
      ...createFileApi(core.clients),
      text: createFileTextApi(createFileTextClients(core.transport)),
    },
    vaults: createVaultApi(core.clients, '/phone'),
    identity: IDENTITY,
    health: createPluginHealthApi(core.transport),
    watch: watchNothing,
  }
}
