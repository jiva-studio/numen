/**
 * The phone screen over a core held in memory: two made-up vaults with their notes, files and relations, one vault
 * in Numen Sync, or one empty vault, the chats with an agent that answers from a few rules, and the real Plex plugin.
 */
import { createFileApi } from '@/entities/file'
import type { IdentityApi, PhoneLink } from '@/entities/identity'
import { createNoteApi } from '@/entities/note'
import type { VaultSync } from '@/entities/synced-vault'
import { createVaultApi, type WatchVaultChanges } from '@/entities/vault'
import { createFileTextApi } from '@/features/file-text'
import { createFileTextClients } from '@/shared/api/clients'
import { NO_APP } from '@/shared/api/numenCore'
import { createPluginHealthApi } from '@/entities/plugin-health'
import { asFailure, asValue } from '@numen/result'
import { createPluginStyles, type VaultChangeEvent } from '@numen/plugin-host'
import { createStoryAiPermission } from '@/testing/aiPermission'
import { createStorySubscription } from '@/testing/subscription'
import { createStoryUsage } from '@/testing/usage'
import { createStoryCore, type StoryTrouble } from './fixtures/core'
import { createStorySyncStatus } from './fixtures/syncStatus'
import { VAULTS, type StoryVault } from './fixtures/vaults'

export { CHATS, agent } from './fixtures/chats'
export {
  COMPUTE_LIMIT,
  SUBSCRIPTION_NEEDED,
  SYNC_FAILURE,
  type StoryTrouble,
} from './fixtures/core'
export { HEARD, useListeningStandIn } from './fixtures/listening'
export { startPlex } from './fixtures/plex'
export {
  focusInPlex,
  getButton,
  getNoteText,
  openNote,
  openView,
  sendMessage,
  writeInNote,
} from './fixtures/steps'
export { EMPTY_VAULTS, type StoryVault } from './fixtures/vaults'

/** What the home screen has of the plugins while none registered a kind and none failed. */
export const NO_PLUGINS = {
  kinds: [],
  styles: createPluginStyles(),
  isLoading: false,
  failure: '',
}

function watchCore(listen: (handler: (event: VaultChangeEvent) => void) => () => void) {
  const watch: WatchVaultChanges = async function* (signal) {
    const waiting: VaultChangeEvent[] = []
    let wake: () => void = () => undefined
    const stop = listen((event) => {
      waiting.push(event)
      wake()
    })
    signal.addEventListener('abort', () => wake())
    try {
      while (!signal.aborted) {
        const next = waiting.shift()
        if (next) {
          yield next
          continue
        }
        await new Promise<void>((resolve) => {
          wake = resolve
        })
      }
    } finally {
      stop()
    }
  }
  return watch
}

/** The link of a new device while the phone shows its QR code; the account server gave it a channel. */
const LINK_CODE: PhoneLink = {
  phase: 'waitingForPeer',
  qrText: 'numen://link?v=1&c=4b7e-2c91-d05a',
  peerName: '',
  peerFingerprint: '',
  accountFingerprint: '8E41 C07A 5D92 3B16 F0A4 27CE 61D8 9B03',
  reason: undefined,
}

const createIdentity = (isBackedUp: boolean): IdentityApi => ({
  getIdentity: () =>
    Promise.resolve(
      asValue({
        accountFingerprint: '8E41 C07A 5D92 3B16 F0A4 27CE 61D8 9B03',
        deviceFingerprint: '2B7F 90D3 A16E 4C58 D02A 7E91 35BC 0F64',
        isBackedUp,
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
    showCode: () => Promise.resolve(asValue(LINK_CODE)),
    readCode: () => Promise.resolve(asFailure('not in the story')),
    getLink: () => Promise.resolve(asValue(LINK_CODE)),
    decide: () => Promise.resolve(asFailure('not in the story')),
    confirmJoin: () => Promise.resolve(asFailure('not in the story')),
    cancel: () => Promise.resolve(asValue(undefined)),
  },
  devices: {
    list: () => Promise.resolve(asFailure('not in the story')),
    revoke: () => Promise.resolve(asFailure('not in the story')),
  },
})

function createStoryVaultSync(vaultId: string, isVaultSynced: boolean): VaultSync {
  const synced = new Set(isVaultSynced ? [vaultId] : [])
  return {
    getState: (id) => Promise.resolve(asValue({ kind: synced.has(id) ? 'on' : 'off', copyId: '' })),
    enable: (id) => {
      synced.add(id)
      return Promise.resolve(asValue(undefined))
    },
    disable: (id) => {
      synced.delete(id)
      return Promise.resolve(asValue(undefined))
    },
  }
}

/**
 * The calls the home screen makes, answered by a core in memory that opens with the first vault on the phone, the
 * notebook by default, and has the trouble.
 */
export function createStoryPhone(
  trouble: StoryTrouble = {},
  onPhone: readonly StoryVault[] = VAULTS,
) {
  const core = createStoryCore(trouble, onPhone)
  const identity = createIdentity(!trouble.hasNoBackup)
  return {
    clients: core.clients,
    getVault: () => ({ id: core.getVault().id, name: core.getVault().name }),
    getEntries: () => core.getVault().entries,
    renameNote: core.renameNote,
    notes: createNoteApi(core.clients.notes),
    files: {
      ...createFileApi(core.clients, 'test.chat-history.service', {
        openFile: () =>
          trouble.failing?.includes('openFile')
            ? Promise.reject(Object.assign(new Error('no app'), { code: NO_APP }))
            : Promise.resolve(),
      }),
      text: createFileTextApi(createFileTextClients(core.transport)),
      syncStatus: createStorySyncStatus(
        core.getVault().id,
        trouble.syncedVault ??
          (trouble.isVaultSynced ? { state: 'connected', lastSyncedAt: '2026-12-21T09:40:00Z' } : {}),
      ),
    },
    vaults: createVaultApi(core.clients, '/phone'),
    identity,
    sync: createStoryVaultSync(core.getVault().id, trouble.isVaultSynced ?? false),
    subscription: createStorySubscription(identity, trouble.subscription),
    health: createPluginHealthApi(core.transport),
    usage: createStoryUsage().api,
    aiPermission: createStoryAiPermission(trouble.aiPermission),
    watch: watchCore(core.listen),
  }
}
