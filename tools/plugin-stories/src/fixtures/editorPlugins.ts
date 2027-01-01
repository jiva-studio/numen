import type { PluginContext, PluginLoaderDeps } from '@numen/plugin-host'

const manifests = import.meta.glob<{ id: string }>(
  '../../../../plugins/{notes,editor-*,todos}/manifest.json',
  { eager: true, import: 'default' },
)
const modules = import.meta.glob<object>(
  '../../../../plugins/{notes,editor-*,todos}/frontend/index.ts',
)
const todos = manifests['../../../../plugins/todos/manifest.json']
if (!todos) throw new Error('Missing Todos manifest')
export const todosId = todos.id

const plugins = new Map(
  Object.entries(manifests).map(([path, manifest]) => {
    const load = modules[path.replace('manifest.json', 'frontend/index.ts')]
    if (!load) throw new Error(`Missing frontend for ${manifest.id}`)
    return [manifest.id, { manifest, load }] as const
  }),
)

export const pluginIds = [...plugins.keys()].filter((id) => id !== todosId)

type Registration = Parameters<NonNullable<PluginContext['register']['addEditorExtension']>>[0]
type Tick = (request: { path: string; line: number; raw: string; isDone: boolean }) => Promise<void>

/** The editor fixture supplies the task write behind the Todos checkbox. */
async function loadTasks(tick: Tick) {
  const entries = import.meta.glob<{
    createTaskExtension: (deps: {
      tick: Tick
      hideFields: boolean
      showError: (message: string) => void
    }) => NonNullable<Registration['extension']>
  }>('../../../../plugins/todos/frontend/editor/ui/taskExtension.ts')
  const load = entries['../../../../plugins/todos/frontend/editor/ui/taskExtension.ts']
  if (!load) throw new Error('Missing Todos editor extension')
  const { createTaskExtension } = await load()
  return {
    activate(plugin: PluginContext) {
      plugin.register.addEditorExtension?.({
        id: 'tasks',
        extension: createTaskExtension({
          tick,
          hideFields: false,
          showError: (message) => {
            throw new Error(message)
          },
        }),
      })
    },
  }
}

export function getEditorPluginId(name: string): string {
  const manifest = manifests[`../../../../plugins/editor-${name}/manifest.json`]
  if (!manifest) throw new Error(`Missing editor plugin ${name}`)
  return manifest.id
}

/** The loader asks for the same manifests and modules it loads in a window. */
export function createEditorPlugins(tick: Tick): Pick<PluginLoaderDeps, 'fetch' | 'importModule'> {
  return {
    fetch: (input) => {
      const url = String(input instanceof Request ? input.url : input)
      const plugin = plugins.get(url.split('/')[2] ?? '')
      const text = url.endsWith('/manifest.json') ? JSON.stringify(plugin?.manifest) : ''
      return Promise.resolve(new Response(text, { status: plugin ? 200 : 404 }))
    },
    importModule: (url) => {
      const id = url.split('/')[2] ?? ''
      if (id === todosId) return loadTasks(tick)
      const plugin = plugins.get(id)
      return plugin ? plugin.load() : Promise.reject(new Error(`Unknown plugin ${url}`))
    },
  }
}
