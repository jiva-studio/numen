/**
 * The parts that read the vault: the note editors, the notes the commands reach, the window
 * streams, the vaults, and the renames and changes of the vault the streams report.
 */
import { watch } from 'vue'
import type { VaultChangeEvent } from '@numen/plugin-host'
import type { SettingsStore } from '@/entities/settings'
import type { createTabNavigation, FileOpeners, WindowTabs } from '@/entities/tab'
import { reportFailure, runInBackground } from '@numen/ui'
import { useCloudVaults, useVaults, watchCloudVaults } from '@/entities/vault'
import { createCommandNotes, createNotes } from '@/features/command-palette'
import { createNoteEditors } from '@/features/file-conflict'
import { createFocusHandlers } from '@/features/focus-requests'
import { createVaultChangeHandlers } from '@/features/vault-changes'
import { useWindowStreams } from '@/features/window-streams'
import { createEmitter } from '@/shared/api/emitter'
import { createStreamReader } from '@/shared/api/stream'
import type { PathRename } from '@/shared/lib/paths'
import type { MessageLog } from '@/shared/model/notices/messages'
import type { WindowApi } from './createWindowApi'

/** What the parts that read the vault use of the tabs and the log of the window. */
export interface VaultServicesDeps {
  readonly api: WindowApi
  readonly log: MessageLog
  readonly windowTabs: WindowTabs
  readonly tabOpeners: FileOpeners
  readonly navigation: ReturnType<typeof createTabNavigation>
  readonly settings?: SettingsStore
}

function createCloudListing(api: WindowApi, settings: SettingsStore) {
  const getServer = () => {
    const provider = settings.state.plugins.value.find((one) =>
      one.capabilities.includes('vault.provider'),
    )
    if (!provider || !settings.read.isPluginEnabled(provider.id)) return undefined
    return JSON.stringify([
      provider.id,
      settings.read.getCommittedSetting([provider.id, 'server']),
      settings.read.getCommittedSetting([provider.id, 'signInServer']),
    ])
  }
  const cloud = useCloudVaults(api.vault.remoteVaults, async () => {
    const server = getServer()
    if (server === undefined) return undefined
    const identity = await api.configuration.identity.account.getIdentity().catch(() => undefined)
    if (!identity || identity.isRevoked) return undefined
    return JSON.stringify([server, identity.accountFingerprint, identity.deviceFingerprint])
  })
  const refresh = () => {
    cloud.invalidate()
    runInBackground(cloud.refresh(), reportFailure)
  }
  const stopSettings = watch(getServer, refresh, { flush: 'sync' })
  const listening = new AbortController()
  const follow = createStreamReader({
    isOpen: () => !listening.signal.aborted,
    setLost: () => undefined,
    reset: cloud.invalidate,
  })
  runInBackground(
    follow(() => api.configuration.identity.changes.watchIdentity(listening.signal), refresh),
    reportFailure,
  )
  return {
    cloud,
    close: () => {
      listening.abort()
      stopSettings()
    },
  }
}

export function createVaultServices(deps: VaultServicesDeps) {
  const { api, log, windowTabs, tabOpeners, navigation } = deps
  const { vault } = api
  const writeMessage = log.getWriter('command')
  const listing = deps.settings && createCloudListing(api, deps.settings)
  const cloud = listing?.cloud ?? useCloudVaults(vault.remoteVaults)
  runInBackground(cloud.refresh(), reportFailure)
  const stopCloud = watchCloudVaults(() => runInBackground(cloud.refresh(), reportFailure))
  const vaults = { ...useVaults({ listVaults: vault.listVaults, log }), cloud }
  const noteEditors = createNoteEditors({
    api: {
      notes: vault.note,
      noteMaking: { createNote: vault.note.createNote, relations: vault.relations },
      quit: api.window.quit,
    },
    log,
    windowTabs,
    isReadOnly: () => vaults.isReadOnly.value,
  })
  const editing = {
    ...noteEditors,
    reached: createNotes([noteEditors.store], tabOpeners, writeMessage),
  }
  const renameEmitter = createEmitter<readonly PathRename[]>()
  const vaultChanges = createEmitter<VaultChangeEvent>()
  const window = useWindowStreams(
    {
      ...vault.vaultState,
      ...api.window.focus,
      getInitialOpenPath: vault.note.getInitialOpenPath,
      watchEdits: vault.note.watchEdits,
      watchTasks: api.window.tasks.watchTasks,
      watchPluginHealth: api.plugins.health.watchPluginHealth,
    },
    {
      ...createVaultChangeHandlers({
        editing,
        navigation,
        renames: renameEmitter,
        notifyPlugins: (event) => vaultChanges.emit(event),
        loadVaults: vaults.loadVaults,
        writeMessage,
      }),
      ...createFocusHandlers({ navigation, tabOpeners, windowTabs, writeMessage }),
    },
  )
  return {
    editing,
    notes: createCommandNotes(editing.reached, windowTabs),
    window: {
      ...window,
      close: () => {
        stopCloud()
        listing?.close()
        window.close()
      },
    },
    vaults,
    renames: renameEmitter,
    vaultChanges,
  }
}
