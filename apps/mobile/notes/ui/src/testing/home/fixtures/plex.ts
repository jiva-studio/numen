/**
 * The real Plex and Taxonomy plugins on the phone, against the core of the phone screen. The plugins are started as
 * the app starts them, through the phone's plugin host and loader; only the files of the page package are stood in
 * for: the manifest the loader fetches and the module it imports, both read from `plugins/`.
 */
import { shallowRef, type Ref } from 'vue'
import { createRelations } from '@numen/plugin-host'
import { asValue } from '@numen/result'
import { createNoteApi, createOpeningPathReader, createPhoneVaultNotes } from '@/entities/note'
import { createPluginSettingValues } from '@/entities/plugin-settings'
import { createNoteCommands } from '@/features/note-create'
import { createPluginFailureReporter } from '@/features/plugin-loading'
import type { MobileClients } from '@/shared/api/clients'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { createPhonePluginHost } from '@/app/plugins/createPhonePluginHost'
import { createPhoneWorkspace } from '@/app/plugins/createPhoneWorkspace'
import { startPhonePlugins } from '@/app/plugins/startPhonePlugins'
import type { Entry } from './entries'
import { createStoryWire } from './taxonomy'

const MANIFESTS = import.meta.glob<{ readonly id: string }>(
  [
    '../../../../../../../../plugins/views-plex-graph/manifest.json',
    '../../../../../../../../plugins/tools-taxonomy/manifest.json',
  ],
  { eager: true, import: 'default' },
)
const MODULES = import.meta.glob<object>([
  '../../../../../../../../plugins/views-plex-graph/frontend/index.ts',
  '../../../../../../../../plugins/tools-taxonomy/frontend/index.ts',
])

/** The manifest and the module of each plugin, by the id of its manifest. */
const PLUGINS = new Map(
  Object.entries(MANIFESTS).map(([path, manifest]) => {
    const folder = path.slice(0, -'manifest.json'.length)
    const load = Object.entries(MODULES).find(([one]) => one === `${folder}frontend/index.ts`)?.[1]
    if (!load) throw new Error(`${folder} has no frontend/index.ts`)
    return [manifest.id, { manifest, load }] as const
  }),
)

const findPlugin = (url: string) => [...PLUGINS].find(([id]) => url.includes(`/${id}/`))?.[1]

const servePageFiles = ((input: RequestInfo | URL) => {
  const url = String(input instanceof Request ? input.url : input)
  const manifest = url.endsWith('manifest.json') ? findPlugin(url)?.manifest : undefined
  return Promise.resolve(new Response(manifest ? JSON.stringify(manifest) : ''))
}) as typeof fetch

const loadModule = (url: string): Promise<object> => {
  const plugin = findPlugin(url)
  return plugin ? plugin.load() : Promise.reject(new Error(`no plugin serves ${url}`))
}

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
}

/** Starts the plugins on the phone's plugin host and returns the host, the failure a plugin reported last and their settings. */
export async function startPlex(deps: PlexDeps) {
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
    settings,
    wire: createStoryWire(deps.getEntries),
    onError: (_pluginId, error) => pluginFailures.reportError(error),
  })
  await startPhonePlugins(phone, [...PLUGINS.keys()], {
    fetch: servePageFiles,
    importModule: loadModule,
  })
  return { phone, failure, settings }
}
