/**
 * The real Plex plugin on the phone, against the core of the phone screen. The plugin is started as the app starts
 * it, through the phone's plugin host and loader; only the files of the page package are stood in for: the manifest
 * the loader fetches and the module it imports, both read from `plugins/`.
 */
import { ref, type Ref } from 'vue'
import { createRelations } from '@numen/plugin-host'
import { asValue } from '@numen/result'
import { createNoteApi, createOpeningPathReader, createPhoneVaultNotes } from '@/entities/note'
import { createPluginSettingValues } from '@/entities/plugin-settings'
import type { MobileClients } from '@/shared/api/clients'
import { createPhonePluginHost } from '@/app/plugins/createPhonePluginHost'
import { createPhoneWorkspace } from '@/app/plugins/createPhoneWorkspace'
import { startPhonePlugins } from '@/app/plugins/startPhonePlugins'

const MANIFESTS = import.meta.glob<{ readonly id: string }>(
  '../../../../../../../../plugins/views-plex-graph/manifest.json',
  { eager: true, import: 'default' },
)
const MODULES = import.meta.glob<object>(
  '../../../../../../../../plugins/views-plex-graph/frontend/index.ts',
)

const [MANIFEST] = Object.values(MANIFESTS)
const [loadModule] = Object.values(MODULES)

const servePageFiles = ((input: RequestInfo | URL) => {
  const url = String(input instanceof Request ? input.url : input)
  return Promise.resolve(
    new Response(url.endsWith('manifest.json') ? JSON.stringify(MANIFEST) : ''),
  )
}) as typeof fetch

/**
 * What the phone screen hands the plex: the clients of the core, the note it is asked to show, the note it says it
 * shows, and where a note it opens goes.
 */
interface PlexDeps {
  readonly clients: MobileClients
  readonly lastPath: Ref<string | null>
  readonly plexPath: Ref<string | null>
  readonly open: (path: string) => void
}

/** Starts the Plex plugin on the phone's plugin host and returns the host, with the errors the plugin reported. */
export async function startPlex(deps: PlexDeps) {
  const errors = ref<readonly string[]>([])
  const showError = (text: string): void => {
    errors.value = [...errors.value, text]
  }
  const notes = createNoteApi(deps.clients.notes)
  const phone = createPhonePluginHost({
    workspace: createPhoneWorkspace({
      lastPath: deps.lastPath,
      readOpeningPath: createOpeningPathReader(notes),
      open: deps.open,
      select: (path) => {
        deps.plexPath.value = path
        deps.lastPath.value = path
      },
      showError,
    }),
    notes: createPhoneVaultNotes(deps.clients.notes, notes),
    relations: createRelations(deps.clients.notes, () => Promise.resolve([])),
    settings: createPluginSettingValues({
      read: () => Promise.resolve(asValue([])),
      write: () => Promise.resolve(asValue(undefined)),
    }),
    onError: (_pluginId, error) => showError(String(error)),
  })
  await startPhonePlugins(phone, [MANIFEST.id], { fetch: servePageFiles, importModule: loadModule })
  return { phone, errors }
}
