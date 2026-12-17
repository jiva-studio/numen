/**
 * The real Plex plugin on the phone, against a core held in memory that serves a made-up vault. The plugin is
 * started as the app starts it, through the phone's plugin host and loader; only the files of the page package
 * are stood in for: the manifest the loader fetches and the module it imports, both read from `plugins/`.
 */
import { ref, type Ref } from 'vue'
import { NOTE_RELATION, NOTE_ROLE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createRelations } from '@numen/plugin-host'
import { createNoteApi, createPhoneVaultNotes } from '@/entities/note'
import { createMobileClients } from '@/shared/api/clients'
import { createPhonePluginHost } from '../../../plugins/createPhonePluginHost'
import { createPhoneWorkspace } from '../../../plugins/createPhoneWorkspace'
import { startPhonePlugins } from '../../../plugins/startPhonePlugins'
import type { StoryVault } from './vaults'

const MANIFESTS = import.meta.glob<{ readonly id: string }>(
  '../../../../../../../../../plugins/views-plex-graph/manifest.json',
  { eager: true, import: 'default' },
)
const MODULES = import.meta.glob<object>(
  '../../../../../../../../../plugins/views-plex-graph/frontend/index.ts',
)

const MANIFEST = Object.values(MANIFESTS)[0]
const loadModule = Object.values(MODULES)[0]

const getTitle = (vault: StoryVault, path: string): string =>
  vault.entries.find((entry) => entry.path === path)?.title ?? path

/** The notes on each side of `focus`: the ones it names and the ones that name it. */
function getSides(vault: StoryVault, focus: string) {
  const entry = vault.entries.find((one) => one.path === focus)
  const naming = (side: 'parents' | 'children' | 'jumps') =>
    vault.entries.filter((one) => one[side]?.includes(focus)).map((one) => one.path)
  const join = (own: readonly string[] | undefined, other: readonly string[]) => [
    ...new Set([...(own ?? []), ...other]),
  ]
  return {
    parents: join(entry?.parents, naming('children')),
    children: join(entry?.children, naming('parents')),
    jumps: join(entry?.jumps, naming('jumps')),
  }
}

/** The graph the core answers for `focus`: its parents, children and jumps, and a line to each. */
function getGraph(vault: StoryVault, focus: string) {
  const note = (path: string) => ({ path, title: getTitle(vault, path) })
  if (!vault.entries.some((entry) => entry.path === focus)) return {}
  const { parents, children, jumps } = getSides(vault, focus)
  return {
    focus: note(focus),
    relatedNotes: [
      ...parents.map((path) => ({ note: note(path), relation: NOTE_RELATION.PARENT })),
      ...children.map((path) => ({ note: note(path), relation: NOTE_RELATION.CHILD })),
      ...jumps.map((path) => ({ note: note(path), relation: NOTE_RELATION.JUMP })),
    ],
    noteConnections: [
      ...parents.map((path) => ({ first: path, second: focus, role: NOTE_ROLE.CHILD })),
      ...children.map((path) => ({ first: focus, second: path, role: NOTE_ROLE.CHILD })),
      ...jumps.map((path) => ({ first: path, second: focus, role: NOTE_ROLE.JUMP })),
    ],
  }
}

const servePageFiles = (async (input: RequestInfo | URL) => {
  const url = String(input instanceof Request ? input.url : input)
  return new Response(url.endsWith('manifest.json') ? JSON.stringify(MANIFEST) : '')
}) as typeof fetch

/** What the phone screen hands the plex: the vault it serves, and where a note the plex opens goes. */
interface PlexDeps {
  readonly vault: () => StoryVault
  readonly lastPath: Ref<string | null>
  readonly open: (path: string) => void
}

/** Starts the Plex plugin on the phone's plugin host and returns the host, with the errors the plugin reported. */
export async function startPlex(deps: PlexDeps) {
  const errors = ref<readonly string[]>([])
  const showError = (text: string): void => {
    errors.value = [...errors.value, text]
  }
  const transport = createCoreTransport({
    notes: {
      listRelatedNotes: (request) => ({
        graphs: request.paths.map((path) => getGraph(deps.vault(), path)),
      }),
      readNote: (request) => ({
        body: deps.vault().entries.find((entry) => entry.path === request.path)?.body ?? '',
      }),
    },
  })
  const clients = createMobileClients(transport)
  const phone = createPhonePluginHost({
    workspace: createPhoneWorkspace({
      lastPath: deps.lastPath,
      readOpeningPath: async () => deps.lastPath.value ?? deps.vault().home,
      open: deps.open,
      showError,
    }),
    notes: createPhoneVaultNotes(clients.notes, createNoteApi(clients.notes)),
    relations: createRelations(clients.notes, async () => []),
    onError: (_pluginId, error) => showError(String(error)),
  })
  if (MANIFEST && loadModule) {
    await startPhonePlugins(phone, [MANIFEST.id], {
      fetch: servePageFiles,
      importModule: loadModule,
    })
  }
  return { phone, errors }
}
