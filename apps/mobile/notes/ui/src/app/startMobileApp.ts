import { ref, shallowRef, type ShallowRef } from 'vue'
import { createRelations } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import { createFileApi, type FileApi } from '@/entities/file'
import { createIdentityApi, type IdentityApi } from '@/entities/identity'
import {
  createNoteApi,
  createOpeningPathReader,
  createPhoneVaultNotes,
  listNotes,
  type NoteApi,
  type NoteRow,
} from '@/entities/note'
import { createSyncApi, type SyncApi } from '@/entities/synced-vault'
import {
  createVaultApi,
  watchVaultChanges,
  type Vault,
  type VaultApi,
  type WatchVaultChanges,
} from '@/entities/vault'
import { createMobileClients, startCore } from '@/shared/api/clients'
import { formatError } from '@/shared/api/errors'
import { createRecoveryWordsApi, type RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { createPhonePluginHost, type PhonePluginHost } from './plugins/createPhonePluginHost'
import { createPhoneWorkspace } from './plugins/createPhoneWorkspace'
import { startPhonePlugins } from './plugins/startPhonePlugins'

/** The domain APIs wired over the single core transport started for the app. */
interface MobileServices {
  readonly notes: NoteApi
  readonly files: FileApi
  readonly listNotes: () => Promise<readonly NoteRow[]>
  readonly watchVault: WatchVaultChanges
  readonly phone: PhonePluginHost
  readonly focus: ReturnType<typeof createFocus>
  readonly identity: IdentityApi
  readonly sync: SyncApi
  readonly words: RecoveryWordsApi
  readonly vaults: VaultApi
  /** The vault the phone shows. */
  readonly openVault: ShallowRef<Vault>
}

function createFocus() {
  const lastPath = ref<string | null>(null)
  const requested = shallowRef<{ readonly path: string } | null>(null)
  const errorMessage = ref('')
  return {
    lastPath,
    requested,
    errorMessage,
    setLastPath: (path: string): void => {
      lastPath.value = path
    },
    open: (path: string): void => {
      requested.value = { path }
    },
    showError: (text: string): void => {
      errorMessage.value = text
    },
    clear: (): void => {
      lastPath.value = null
      requested.value = null
      errorMessage.value = ''
    },
  }
}

/** The folder the core takes the vaults the person makes on the phone in. */
const getVaultsFolder = (dir: string): string => `${dir.replace(/\/+$/, '')}/vaults`

/** Starts the native core once, wires the domain APIs over its single transport and starts the shipped plugins. */
export async function startMobileApp(): Promise<MobileServices> {
  const { transport, plugins, syncService, dir } = await startCore()
  const clients = createMobileClients(transport)
  const vaults = createVaultApi(clients, getVaultsFolder(dir))
  const shown = await vaults.getOpenVault()
  if (!shown.ok) throw new Error(shown.error)
  const openVault = shallowRef<Vault>(shown.value)
  const notes = createNoteApi(clients.notes)
  const focus = createFocus()
  const phone = createPhonePluginHost({
    workspace: createPhoneWorkspace({
      lastPath: focus.lastPath,
      readOpeningPath: createOpeningPathReader(notes),
      open: focus.open,
      showError: focus.showError,
    }),
    notes: createPhoneVaultNotes(clients.notes, notes),
    relations: createRelations(clients.notes, () => Promise.resolve([])),
    onError: (_pluginId, error) => focus.showError(formatError(error)),
  })
  const shipped = JSON.parse(String(import.meta.env.VITE_NUMEN_PLUGINS ?? '[]')) as readonly string[]
  runInBackground(startPhonePlugins(phone, shipped), reportFailure)
  return {
    notes,
    files: createFileApi(clients.files),
    listNotes: () => listNotes(clients.files),
    watchVault: (signal) => watchVaultChanges(clients.vault, signal),
    phone,
    focus,
    identity: createIdentityApi(clients.identity),
    sync: createSyncApi(plugins, syncService, () => openVault.value.id),
    vaults,
    openVault,
    words: createRecoveryWordsApi(),
  }
}
