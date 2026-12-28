/**
 * The files of the plugins the page package carries, as the loader asks for them: the manifest it fetches and the
 * module it imports, both read from `plugins/`.
 */
const MANIFESTS = import.meta.glob<{ readonly id: string }>(
  [
    '../../../../../../../../plugins/views-plex-graph/manifest.json',
    '../../../../../../../../plugins/tools-taxonomy/manifest.json',
    '../../../../../../../../plugins/notes/manifest.json',
  ],
  { eager: true, import: 'default' },
)
const ENGLISH = import.meta.glob<Readonly<Record<string, string>>>(
  [
    '../../../../../../../../plugins/views-plex-graph/locales/en.json',
    '../../../../../../../../plugins/tools-taxonomy/locales/en.json',
    '../../../../../../../../plugins/notes/locales/en.json',
  ],
  { eager: true, import: 'default' },
)
const MODULES = import.meta.glob<object>([
  '../../../../../../../../plugins/views-plex-graph/frontend/index.ts',
  '../../../../../../../../plugins/tools-taxonomy/frontend/index.ts',
  '../../../../../../../../plugins/notes/frontend/index.ts',
])

/** The id of the plugin Notes, which draws a note. */
export const NOTES_PLUGIN = 'md.numen.notes'

/** The manifest with the English sentence in place of each key. */
const translateManifest = (
  manifest: { readonly id: string },
  english: Readonly<Record<string, string>> = {},
) =>
  JSON.parse(JSON.stringify(manifest), (_field, value: unknown) =>
    typeof value === 'string' ? (english[value] ?? value) : value,
  ) as { readonly id: string }

/** The manifest and the module of each plugin, by the id of its manifest. */
const PLUGINS = new Map(
  Object.entries(MANIFESTS).map(([path, manifest]) => {
    const folder = path.slice(0, -'manifest.json'.length)
    const load = Object.entries(MODULES).find(([one]) => one === `${folder}frontend/index.ts`)?.[1]
    if (!load) throw new Error(`${folder} has no frontend/index.ts`)
    return [
      manifest.id,
      { manifest: translateManifest(manifest, ENGLISH[`${folder}locales/en.json`]), load },
    ] as const
  }),
)

export const PLUGIN_IDS: readonly string[] = [...PLUGINS.keys()]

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
