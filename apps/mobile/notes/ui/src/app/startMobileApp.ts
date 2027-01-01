import { shallowRef, type ShallowRef } from 'vue'
import { browserKeyboard, browserTimer, type Keyboard, type Timer } from '@numen/mobile-ui'
import { createRelations, type VaultChangeEvent } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import { createFileApi, createPhoneVaultAttachments, type FileApi } from '@/entities/file'
import type { IdentityApi } from '@/entities/identity'
import {
  createNoteApi,
  createOpeningPathReader,
  createPhoneVaultNotes,
  type NoteApi,
  type RecentStorage,
} from '@/entities/note'
import {
  createPluginSettingsApi,
  createPluginSettingValues,
  type PluginSettingsApi,
} from '@/entities/plugin-settings'
import type { SearchSettingsApi } from '@/entities/semantic-search'
import { createPluginHealthApi, type PluginHealthApi } from '@/entities/plugin-health'
import { createCloudDataApi, type CloudDataApi } from '@/entities/cloud-data'
import type { SubscriptionApi } from '@/entities/subscription'
import type { UsageApi } from '@/entities/usage'
import { createThemeSource, type ThemeSource } from '@/entities/theme'
import {
  createVaultApi,
  createVaultWatch,
  followRenames,
  readOpenVault,
  type Vault,
  type VaultApi,
  type WatchVaultChanges,
} from '@/entities/vault'
import { createDictationApi, type DictationApi } from '@/features/dictation'
import type { ChatSettingsApi } from '@/features/agent-chat'
import { createFileTextApi, type FileTextApi } from '@/features/file-text'
import { createNoteCommands } from '@/features/note-create'
import { createPhoneNoteBuffer } from '@/features/note-editor'
import { createPluginFailureReporter } from '@/features/plugin-loading'
import type { StorePurchases } from '@/features/store-purchase'
import type { SettingsState } from '@/features/settings-state'
import {
  createFileTextClients,
  createMobileClients,
  createSettingsClients,
  createThemeClients,
  startCore,
} from '@/shared/api/clients'
import { NumenCore } from '@/shared/api/numenCore'
import { watchScreenHidden } from '@/shared/api/screen'
import { createRecoveryWordsApi, type RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { createFocus } from './createFocus'
import { createIdentityApis } from './createIdentityApis'
import { createMobileAgent } from './createMobileAgent'
import { createSyncServices, type SyncServices } from './createSyncServices'
import { createSettingsServices } from './createSettingsServices'
import { createPhonePluginHost, type PhonePluginHost } from './plugins/createPhonePluginHost'
import { createPluginTabServices } from '@/features/plugin-tab'
import { createPhoneWorkspace } from './plugins/createPhoneWorkspace'
import { startShippedPlugins } from './plugins/startShippedPlugins'

/** The key of the health item of Numen Compute at its limit; the text of the item names the day the limit ends. */
const LIMIT_KEY = 'limit'

/** The domain APIs wired over the single core transport started for the app. */
interface MobileServices
  extends
    Pick<SyncServices, 'sync' | 'syncedData'>,
    Pick<ReturnType<typeof createSettingsServices>, 'historyData' | 'onVaultRename'> {
  readonly wire: { readonly origin: string; readonly token: string }
  readonly close: () => Promise<void>
  readonly notes: NoteApi
  readonly files: FileApi & {
    readonly text: FileTextApi
    readonly syncStatus: SyncServices['sync']
  }
  readonly watchVault: WatchVaultChanges
  readonly reportVaultChange: (event: VaultChangeEvent) => void
  readonly phone: PhonePluginHost
  readonly focus: ReturnType<typeof createFocus>
  readonly requestedTab: ReturnType<typeof createPluginTabServices>['requested']
  readonly identity: IdentityApi
  readonly agent: ReturnType<typeof createMobileAgent>
  readonly dictation: DictationApi
  readonly words: RecoveryWordsApi
  readonly menu: {
    readonly vaults: VaultApi
    readonly health: PluginHealthApi
    readonly usage: UsageApi
    readonly subscription: SubscriptionApi
    readonly sync: SyncServices['vaultSync']
  }
  readonly searchSettings: SearchSettingsApi
  readonly chatSettings: ChatSettingsApi
  readonly settingsState: SettingsState
  readonly themes: ThemeSource | undefined
  readonly account: {
    readonly settings: PluginSettingsApi
    readonly subscription: SubscriptionApi
    readonly purchases: StorePurchases
    readonly cloudData: CloudDataApi
    readonly legal: Awaited<ReturnType<typeof startCore>>['legal']
  }
  readonly openVault: ShallowRef<Vault>
  readonly device: {
    readonly timer: Timer
    readonly keyboard: Keyboard
    readonly storage: RecentStorage
  }
}

function createChangeReporter(
  phone: PhonePluginHost,
  focus: ReturnType<typeof createFocus>,
  onChange: (event: VaultChangeEvent) => void,
): (event: VaultChangeEvent) => void {
  return (event) => {
    onChange(event)
    phone.emitVaultChange(event)
    followRenames(event, [focus.lastPath, focus.plexPath])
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

function createAccount(
  core: Awaited<ReturnType<typeof startCore>>,
  deps: Pick<MobileServices['account'], 'settings' | 'subscription' | 'purchases'>,
): MobileServices['account'] {
  return {
    settings: deps.settings,
    subscription: deps.subscription,
    purchases: deps.purchases,
    cloudData: createCloudDataApi(core.plugins, core.accountService),
    legal: core.legal,
  }
}

function createDictation(
  clients: ReturnType<typeof createMobileClients>,
  agent: MobileServices['agent'],
  readLimitLine: () => Promise<string | undefined>,
): MobileServices['dictation'] {
  const isAllowed = () => agent.permission.state.value === 'allowed'
  return createDictationApi(clients.connectionCalls, NumenCore, readLimitLine, isAllowed)
}

function createVaultServices(
  clients: ReturnType<typeof createMobileClients>,
  core: Awaited<ReturnType<typeof startCore>>,
) {
  const pluginSettings = createPluginSettingValues(
    createPluginSettingsApi(createSettingsClients(core.transport)),
  )
  const vaults = createVaultApi(clients, core.dir, () =>
    pluginSettings.getProviderScope('vault.provider'),
  )
  pluginSettings.watchProvider('vault.provider', () => vaults.synced.clear())
  return { vaults, pluginSettings }
}

/** Starts the native core once, wires the domain APIs over its single transport and starts the shipped plugins. */
export async function startMobileApp(): Promise<MobileServices> {
  const core = await startCore()
  const { transport, wire } = core
  const clients = createMobileClients(transport)
  const health = createPluginHealthApi(transport)
  const readLimitLine = () => health.readHealthText(core.computeService, LIMIT_KEY)
  const { vaults, pluginSettings } = createVaultServices(clients, core)
  const { identity, storage, usage, subscription, purchases } = createIdentityApis(
    clients,
    core,
    () => vaults.synced.clear(),
  )
  const openVault = shallowRef<Vault>(await readOpenVault(vaults))
  const agent = createMobileAgent(core, () => openVault.value.id, readLimitLine)
  const themes = await readThemes(transport)
  const notes = createNoteApi(clients.notes)
  const noteViews = createPhoneNoteBuffer(notes, browserTimer, () => openVault.value.id)
  const stopHidden = watchScreenHidden(() => runInBackground(noteViews.flush(), reportFailure))
  const focus = createFocus()
  const pluginFailures = createPluginFailureReporter(focus.showFailure)
  const tabs = createPluginTabServices(transport, () => openVault.value)
  const phone = createPhonePluginHost({
    noteBuffer: noteViews.buffer,
    resolveLink: async (from, name) => (await notes.findNotePaths([name], from)).get(name) ?? '',
    workspace: createPhoneWorkspace({
      lastPath: focus.lastPath,
      readOpeningPath: createOpeningPathReader(notes, focus.lastPath),
      open: focus.open,
      select: (path) => {
        focus.setLastPath(path)
        focus.plexPath.value = path
      },
      showError: pluginFailures.reportMessage,
    }),
    commands: createNoteCommands(() => {
      focus.requested.value = { isNewNote: true }
    }),
    notes: createPhoneVaultNotes(clients.notes, notes, clients.search),
    attachments: createPhoneVaultAttachments(clients.files),
    relations: createRelations(clients.notes, () => Promise.resolve([])),
    tabs,
    settings: pluginSettings,
    wire,
    onError: (_pluginId, error) => pluginFailures.reportError(error),
  })
  const loading = startShippedPlugins(phone, pluginSettings.api)
  runInBackground(loading, reportFailure)
  const settingsServices = createSettingsServices(core, clients, openVault, {
    identity,
    vaults,
    settings: pluginSettings.api,
    storage,
  })
  const { sync, syncedData, vaultSync } = createSyncServices(
    core,
    () => openVault.value.id,
    storage,
  )
  return {
    wire,
    close: async (): Promise<void> => {
      stopHidden()
      await noteViews.flush()
      const loader = await loading.catch(() => undefined)
      await loader?.close()
    },
    notes: { ...notes, openNote: noteViews.openNote },
    files: {
      ...createFileApi(clients, core.chatHistoryService),
      text: createFileTextApi(createFileTextClients(transport)),
      syncStatus: sync,
    },
    watchVault: createVaultWatch(clients.vault),
    reportVaultChange: createChangeReporter(phone, focus, noteViews.onChange),
    phone,
    focus,
    requestedTab: tabs.requested,
    identity,
    agent,
    dictation: createDictation(clients, agent, readLimitLine),
    sync,
    syncedData,
    menu: { vaults, health, usage, subscription, sync: vaultSync },
    openVault,
    themes,
    words: createRecoveryWordsApi(),
    ...settingsServices,
    account: createAccount(core, { settings: pluginSettings.api, subscription, purchases }),
    device: { timer: browserTimer, keyboard: browserKeyboard, storage },
  }
}
