import { ref, shallowRef, type ShallowRef } from 'vue'
import { browserKeyboard, browserTimer, type Keyboard, type Timer } from '@numen/mobile-ui'
import { createRelations, type VaultChangeEvent } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import { createFileApi, type FileApi } from '@/entities/file'
import type { IdentityApi } from '@/entities/identity'
import {
  createNoteApi,
  createOpeningPathReader,
  createPhoneVaultNotes,
  type NoteApi,
  type NoteRequest,
  type RecentStorage,
} from '@/entities/note'
import {
  createPluginSettingsApi,
  createPluginSettingValues,
  type PluginSettingsApi,
} from '@/entities/plugin-settings'
import type { SearchSettingsApi } from '@/entities/semantic-search'
import { createCloudDataApi, type CloudDataApi } from '@/entities/cloud-data'
import type { SubscriptionApi } from '@/entities/subscription'
import { createSyncApi, type SyncApi } from '@/entities/synced-vault'
import type { UsageApi } from '@/entities/usage'
import { createThemeSource, type ThemeSource } from '@/entities/theme'
import {
  createVaultApi,
  followRenames,
  readOpenVault,
  watchVaultChanges,
  type Vault,
  type VaultApi,
  type WatchVaultChanges,
} from '@/entities/vault'
import { createAgentApi, type Agent } from '@/features/agent-chat'
import { createDictationApi, type DictationApi } from '@/features/dictation'
import { createFileTextApi, type FileTextApi } from '@/features/file-text'
import { createNoteCommands } from '@/features/note-create'
import { createPluginHealthApi, type PluginHealthApi } from '@/features/plugin-health'
import type { StorePurchases } from '@/features/store-purchase'
import type { SettingsState } from '@/features/settings-state'
import {
  createAgentClients,
  createFileTextClients,
  createMobileClients,
  createSettingsClients,
  createThemeClients,
  startCore,
} from '@/shared/api/clients'
import { formatError } from '@/shared/api/errors'
import { NumenCore } from '@/shared/api/numenCore'
import { createRecoveryWordsApi, type RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { createIdentityApis } from './createIdentityApis'
import { createSettingsServices } from './createSettingsServices'
import { createPhonePluginHost, type PhonePluginHost } from './plugins/createPhonePluginHost'
import { createPhoneWorkspace } from './plugins/createPhoneWorkspace'
import { startPhonePlugins } from './plugins/startPhonePlugins'

/** The health item Numen Compute reports while its limit is reached; its text names the day the limit ends. */
const COMPUTE_LIMIT = 'md.numen.compute/limit'

/** The domain APIs wired over the single core transport started for the app. */
interface MobileServices {
  readonly wire: { readonly origin: string; readonly token: string }
  readonly close: () => Promise<void>
  readonly notes: NoteApi
  readonly files: FileApi & { readonly text: FileTextApi }
  readonly watchVault: WatchVaultChanges
  readonly reportVaultChange: (event: VaultChangeEvent) => void
  readonly phone: PhonePluginHost
  readonly focus: ReturnType<typeof createFocus>
  readonly identity: IdentityApi
  readonly agent: Agent
  readonly dictation: DictationApi
  readonly sync: SyncApi
  readonly words: RecoveryWordsApi
  readonly menu: {
    readonly vaults: VaultApi
    readonly health: PluginHealthApi
    readonly usage: UsageApi
  }
  readonly searchSettings: SearchSettingsApi
  readonly settingsState: SettingsState
  readonly themes: ThemeSource | undefined
  readonly account: {
    readonly settings: PluginSettingsApi
    readonly subscription: SubscriptionApi
    readonly purchases: StorePurchases
    readonly cloudData: CloudDataApi
    readonly legal: { readonly terms: string; readonly privacy: string }
    readonly subscriptionsUrl: string
  }
  readonly openVault: ShallowRef<Vault>
  readonly device: {
    readonly timer: Timer
    readonly keyboard: Keyboard
    readonly storage: RecentStorage
  }
}

function createFocus() {
  const lastPath = ref<string | null>(null)
  const plexPath = ref<string | null>(null)
  const requested = shallowRef<NoteRequest | null>(null)
  const errorMessage = ref('')
  return {
    lastPath,
    plexPath,
    requested,
    errorMessage,
    /** Sets the note for Plex to move to, so the note Plex moved to by itself is not the one it shows any more. */
    setLastPath: (path: string): void => {
      lastPath.value = path
      plexPath.value = null
    },
    open: (path: string): void => {
      requested.value = { path }
    },
    showError: (text: string): void => {
      errorMessage.value = text
    },
    clear: (): void => {
      lastPath.value = null
      plexPath.value = null
      requested.value = null
      errorMessage.value = ''
    },
  }
}

function createChangeReporter(
  phone: PhonePluginHost,
  focus: ReturnType<typeof createFocus>,
): (event: VaultChangeEvent) => void {
  return (event) => {
    phone.emitVaultChange(event)
    followRenames(event, [focus.lastPath, focus.plexPath])
  }
}

function getShippedPlugins(): readonly string[] {
  return JSON.parse(String(import.meta.env.VITE_NUMEN_PLUGINS ?? '[]')) as readonly string[]
}

function createLimitLineReader(health: PluginHealthApi): () => Promise<string | undefined> {
  return async () => {
    const lines = await health.readHealthLines()
    return lines.find((line) => line.id === COMPUTE_LIMIT)?.text
  }
}

async function readThemes(
  transport: Parameters<typeof createThemeClients>[0],
): Promise<ThemeSource | undefined> {
  try {
    return await createThemeSource(createThemeClients(transport))
  } catch (error) {
    // A phone whose themes cannot be read draws in the theme of Numen.
    reportFailure(error)
    return undefined
  }
}

/** Starts the native core once, wires the domain APIs over its single transport and starts the shipped plugins. */
export async function startMobileApp(): Promise<MobileServices> {
  const core = await startCore()
  const { transport, plugins, wire, dir } = core
  const clients = createMobileClients(transport)
  // The stored usage and subscription load while the reads below run, so the first opening finds them.
  const { identity, storage, usage, subscription, purchases } = createIdentityApis(clients, core)
  const health = createPluginHealthApi(transport)
  const readLimitLine = createLimitLineReader(health)
  const vaults = createVaultApi(clients, dir)
  const openVault = shallowRef<Vault>(await readOpenVault(vaults))
  const themes = await readThemes(transport)
  const notes = createNoteApi(clients.notes)
  const focus = createFocus()
  const pluginSettings = createPluginSettingValues(
    createPluginSettingsApi(createSettingsClients(transport)),
  )
  const phone = createPhonePluginHost({
    workspace: createPhoneWorkspace({
      lastPath: focus.lastPath,
      readOpeningPath: createOpeningPathReader(notes, focus.lastPath),
      open: focus.open,
      select: (path) => {
        focus.setLastPath(path)
        focus.plexPath.value = path
      },
      showError: focus.showError,
    }),
    commands: createNoteCommands(() => {
      focus.requested.value = { isNewNote: true }
    }),
    notes: createPhoneVaultNotes(clients.notes, notes, clients.search),
    relations: createRelations(clients.notes, () => Promise.resolve([])),
    settings: pluginSettings,
    wire,
    onError: (_pluginId, error) => focus.showError(formatError(error)),
  })
  const loading = pluginSettings.api
    .read()
    .then(() => startPhonePlugins(phone, getShippedPlugins()))
  runInBackground(loading, reportFailure)
  const { searchSettings, settingsState } = createSettingsServices(transport, clients, {
    identity,
    vaults,
    settings: pluginSettings.api,
    storage,
  })
  return {
    wire,
    close: async (): Promise<void> => {
      // A start that failed was reported where it ran.
      const loader = await loading.catch(() => undefined)
      await loader?.close()
    },
    notes,
    files: {
      ...createFileApi(clients),
      text: createFileTextApi(createFileTextClients(transport)),
    },
    watchVault: (signal) => watchVaultChanges(clients.vault, signal),
    reportVaultChange: createChangeReporter(phone, focus),
    phone,
    focus,
    identity,
    agent: createAgentApi(createAgentClients(transport), readLimitLine),
    dictation: createDictationApi(clients.connectionCalls, NumenCore, readLimitLine),
    sync: createSyncApi(plugins, core.syncService, () => openVault.value.id),
    menu: { vaults, health, usage },
    openVault,
    themes,
    words: createRecoveryWordsApi(),
    searchSettings,
    settingsState,
    account: {
      settings: pluginSettings.api,
      subscription,
      purchases,
      cloudData: createCloudDataApi(plugins, core.accountService),
      legal: core.legal,
      subscriptionsUrl: core.subscriptionsUrl,
    },
    device: { timer: browserTimer, keyboard: browserKeyboard, storage },
  }
}
