/**
 * The real plugins of the phone, Plex, Taxonomy and Notes, against the core of the phone screen. The plugins are
 * started as the app starts them, through the phone's plugin host and loader; only the files of the page package are
 * stood in for.
 */
import { shallowRef, type Ref } from 'vue'
import { createCoreTransport } from '@numen/core-client/testing'
import { createPluginHistory, createRelations, setPluginLocales } from '@numen/plugin-host'
import { asValue } from '@numen/result'
import { createTranslator } from '@numen/ui'
import { createNoteApi, createOpeningPathReader, createPhoneVaultNotes } from '@/entities/note'
import { createPluginSettingValues } from '@/entities/plugin-settings'
import { createNoteCommands } from '@/features/note-create'
import { createPluginFailureReporter } from '@/features/plugin-loading'
import { createAgentClients, type MobileClients } from '@/shared/api/clients'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { createPhonePluginHost } from '@/app/plugins/createPhonePluginHost'
import { createPhoneVaults } from '@/app/plugins/createPhoneVaults'
import { createPhoneWorkspace } from '@/app/plugins/createPhoneWorkspace'
import { startPhonePlugins } from '@/app/plugins/startPhonePlugins'
import type { Entry } from './entries'
import { PLUGIN_FILES, PLUGIN_IDS, PLUGIN_LOCALES } from './pluginFiles'
import { createStoryWire } from './taxonomy'

/**
 * What the phone screen hands the plex: the clients of the core, the files of the vault in view, the note it is asked
 * to show, the note it says it shows, where a note it opens goes, and who asks the title of a note it makes.
 */
interface PlexDeps {
  readonly clients: MobileClients
  readonly getEntries: () => readonly Entry[]
  readonly lastPath: Ref<string | null>
  readonly plexPath: Ref<string | null>
  readonly open: (path: string) => void
  readonly askNewNote: () => void
  /** The core the history is read from, the vault in view and where an opened plugin tab goes. */
  readonly transport?: Parameters<typeof createAgentClients>[0]
  readonly getVault?: () => { readonly id: string; readonly name: string }
  readonly openTab?: (tab: string) => void
}

/** Starts the plugins of `ids`, all by default, on the phone's plugin host and returns the host, the failure a plugin reported last and their settings. */
export async function startPlex(deps: PlexDeps, ids: readonly string[] = PLUGIN_IDS) {
  setPluginLocales(PLUGIN_LOCALES, createTranslator)
  const failure = shallowRef<ActionFailure | null>(null)
  const pluginFailures = createPluginFailureReporter((next) => {
    failure.value = next
  })
  const notes = createNoteApi(deps.clients.notes)
  const settings = createPluginSettingValues({
    read: () => Promise.resolve(asValue([])),
    write: () => Promise.resolve(asValue(undefined)),
  })
  const phone = createPhonePluginHost({
    workspace: createPhoneWorkspace({
      lastPath: deps.lastPath,
      readOpeningPath: createOpeningPathReader(notes, deps.lastPath),
      open: deps.open,
      select: (path) => {
        deps.plexPath.value = path
        deps.lastPath.value = path
      },
      showError: pluginFailures.reportMessage,
    }),
    commands: createNoteCommands(deps.askNewNote),
    notes: createPhoneVaultNotes(deps.clients.notes, notes, deps.clients.search),
    relations: createRelations(deps.clients.notes, () => Promise.resolve([])),
    history: createPluginHistory(
      createAgentClients(deps.transport ?? createCoreTransport({})).history,
    ),
    vaults: createPhoneVaults(deps.getVault ?? (() => ({ id: '', name: '' }))),
    openTab: deps.openTab ?? (() => undefined),
    settings,
    wire: createStoryWire(deps.getEntries),
    onError: (_pluginId, error) => pluginFailures.reportError(error),
  })
  await startPhonePlugins(phone, ids, PLUGIN_FILES)
  return { phone, failure, settings }
}
