import type { PluginLoaderDeps } from '@numen/plugin-host'

const manifests = import.meta.glob<{ id: string }>(
  '../../../../plugins/{notes,editor-*}/manifest.json',
  { eager: true, import: 'default' },
)
const modules = import.meta.glob<object>('../../../../plugins/{notes,editor-*}/frontend/index.ts')

const plugins = new Map(
  Object.entries(manifests).map(([path, manifest]) => {
    const load = modules[path.replace('manifest.json', 'frontend/index.ts')]
    if (!load) throw new Error(`Missing frontend for ${manifest.id}`)
    return [manifest.id, { manifest, load }] as const
  }),
)

export const pluginIds = [...plugins.keys()]

export function getEditorPluginId(name: string): string {
  const manifest = manifests[`../../../../plugins/editor-${name}/manifest.json`]
  if (!manifest) throw new Error(`Missing editor plugin ${name}`)
  return manifest.id
}

/** The loader asks for the same manifests and modules it loads in a window. */
export const editorPlugins: Pick<PluginLoaderDeps, 'fetch' | 'importModule'> = {
  fetch: (input) => {
    const url = String(input instanceof Request ? input.url : input)
    const plugin = plugins.get(url.split('/')[2] ?? '')
    const text = url.endsWith('/manifest.json') ? JSON.stringify(plugin?.manifest) : ''
    return Promise.resolve(new Response(text, { status: plugin ? 200 : 404 }))
  },
  importModule: (url) => {
    const plugin = plugins.get(url.split('/')[2] ?? '')
    return plugin ? plugin.load() : Promise.reject(new Error(`Unknown plugin ${url}`))
  },
}
