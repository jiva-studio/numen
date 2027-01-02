/**
 * The files of the plugins the page package carries, as the loader asks for them: the manifest it fetches and the
 * module it imports, both read from `plugins/`.
 */
const MANIFESTS = import.meta.glob<{ readonly id: string }>(
  [
    '../../../../../../../../plugins/views-plex-graph/manifest.json',
    '../../../../../../../../plugins/tools-taxonomy/manifest.json',
    '../../../../../../../../plugins/notes/manifest.json',
    '../../../../../../../../plugins/editor-*/manifest.json',
    '../../../../../../../../plugins/tools-history/manifest.json',
  ],
  { eager: true, import: 'default' },
)
const LOCALES = import.meta.glob<string>(
  [
    '../../../../../../../../plugins/views-plex-graph/locales/*.json',
    '../../../../../../../../plugins/tools-taxonomy/locales/*.json',
    '../../../../../../../../plugins/notes/locales/*.json',
    '../../../../../../../../plugins/editor-*/locales/*.json',
    '../../../../../../../../plugins/tools-history/locales/*.json',
  ],
  { eager: true, query: '?raw', import: 'default' },
)
const MODULES = import.meta.glob<object>([
  '../../../../../../../../plugins/views-plex-graph/frontend/index.ts',
  '../../../../../../../../plugins/tools-taxonomy/frontend/index.ts',
  '../../../../../../../../plugins/notes/frontend/index.ts',
  '../../../../../../../../plugins/editor-*/frontend/index.ts',
  '../../../../../../../../plugins/tools-history/frontend/index.ts',
])

/** The id of the plugin Notes, which draws a note. */
export const NOTES_PLUGIN = 'md.numen.notes'

/** The manifest and the module of each plugin, by the id of its manifest. */
const PLUGINS = new Map(
  Object.entries(MANIFESTS).map(([path, manifest]) => {
    const folder = path.slice(0, -'manifest.json'.length)
    const load = Object.entries(MODULES).find(([one]) => one === `${folder}frontend/index.ts`)?.[1]
    if (!load) throw new Error(`${folder} has no frontend/index.ts`)
    return [manifest.id, { manifest, load }] as const
  }),
)

export const PLUGIN_IDS: readonly string[] = [...PLUGINS.keys()]

/** The locale files of each plugin by language, as the core sends them with the settings. */
export const PLUGIN_LOCALES = Object.entries(MANIFESTS).map(([path, { id }]) => {
  const folder = `${path.slice(0, -'manifest.json'.length)}locales/`
  const files = Object.entries(LOCALES).filter(([file]) => file.startsWith(folder))
  return {
    id,
    locales: Object.fromEntries(
      files.map(([file, text]) => [file.slice(folder.length, -'.json'.length), text]),
    ),
  }
})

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

export const PLUGIN_FILES = { fetch: servePageFiles, importModule: loadModule }
