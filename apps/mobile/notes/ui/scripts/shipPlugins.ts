/**
 * The plugin frontends the page package carries. Each is copied from its built folder to the paths the plugin loader
 * fetches (`plugin/<id>/manifest.json`, `plugin/<id>/dist/index.js`, `plugin/<id>/dist/styles.css`), and the page is
 * told their ids through `import.meta.env.VITE_NUMEN_PLUGINS`. The dev server answers the same paths from the plugin
 * folders.
 */
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { extname, join, relative, sep } from 'node:path'
import type { Connect, Plugin } from 'vite'

const PHONE_TARGET = 'mobile.notes'

/** The built modules, styles and fonts the plugin can load from its own folder. */
const CONTENT_TYPES: ReadonlyMap<string, string> = new Map([
  ['.js', 'text/javascript'],
  ['.css', 'text/css'],
  ['.woff2', 'font/woff2'],
  ['.woff', 'font/woff'],
  ['.ttf', 'font/ttf'],
])

const PLUGIN_PATH = /^\/plugin\/([^/]+)\/(.+)$/

export interface ShippedPlugin {
  readonly id: string
  readonly folder: string
}

interface PluginManifest {
  readonly id: string
  readonly targets?: readonly string[]
  readonly contributes?: { readonly frameOrigins?: readonly string[] }
}

const readManifest = (root: string, folder: string): PluginManifest =>
  JSON.parse(readFileSync(join(root, 'plugins', folder, 'manifest.json'), 'utf8')) as PluginManifest

/** The packaged page has a fixed policy. Only shipped manifests can name frame origins. */
function getFrameSources(root: string, plugins: readonly ShippedPlugin[]): string {
  const origins = new Set<string>()
  for (const { folder } of plugins) {
    for (const origin of readManifest(root, folder).contributes?.frameOrigins ?? []) {
      const url = new URL(origin)
      if (url.origin !== origin || !/^https:\/\/[a-z0-9.-]+(?::\d+)?$/u.test(origin)) {
        throw new Error(`plugins/${folder}: invalid frame origin`)
      }
      origins.add(origin)
    }
  }
  return origins.size ? [...origins].join(' ') : "'none'"
}

/**
 * The plugins in `folders` of `root/plugins`, by the id of their manifest. Throws for a plugin that does not run on
 * the phone or whose frontend is not built.
 */
export function readShippedPlugins(root: string, folders: readonly string[]): ShippedPlugin[] {
  return folders.map((folder) => {
    const manifest = readManifest(root, folder)
    if (!(manifest.targets ?? []).includes(PHONE_TARGET)) {
      throw new Error(`plugins/${folder}: manifest.json does not list the target ${PHONE_TARGET}`)
    }
    if (!existsSync(join(root, 'plugins', folder, 'dist', 'index.js'))) {
      throw new Error(`plugins/${folder}: dist/index.js is missing; build the plugin first`)
    }
    return { id: manifest.id, folder }
  })
}

function getPluginFiles(folder: string): ReadonlyMap<string, string> {
  const files = new Map([['manifest.json', 'application/json']])
  for (const entry of readdirSync(join(folder, 'dist'), { recursive: true, withFileTypes: true })) {
    const type = CONTENT_TYPES.get(extname(entry.name))
    if (!entry.isFile() || !type) continue
    const path = relative(folder, join(entry.parentPath, entry.name)).split(sep).join('/')
    files.set(path, type)
  }
  return files
}

function createPluginFileServer(
  root: string,
  getShipped: () => readonly ShippedPlugin[],
): Connect.NextHandleFunction {
  return (req, res, next) => {
    const matched = PLUGIN_PATH.exec(new URL(req.url ?? '/', 'http://localhost').pathname)
    if (matched === null) {
      next()
      return
    }
    const [, id, file] = matched
    const plugin = getShipped().find((shipped) => shipped.id === id)
    const folder = plugin && join(root, 'plugins', plugin.folder)
    const type = folder && getPluginFiles(folder).get(file)
    if (!type || !folder) {
      res.statusCode = 404
      res.end()
      return
    }
    res.setHeader('Content-Type', type)
    res.end(readFileSync(join(folder, file)))
  }
}

/**
 * The Vite plugin that puts the plugins in `folders` of `root/plugins` into the built page and serves them in dev. The
 * dev server answers `/plugin/<id>/<file>` from the plugin folders, and 404 for any other file under `/plugin/`.
 */
export function createShipPluginsPlugin(root: string, folders: readonly string[]): Plugin {
  let shipped: ShippedPlugin[] = []
  return {
    name: 'numen-ship-plugins',
    config: () => {
      shipped = readShippedPlugins(root, folders)
      const ids = JSON.stringify(shipped.map((plugin) => plugin.id))
      return { define: { 'import.meta.env.VITE_NUMEN_PLUGINS': JSON.stringify(ids) } }
    },
    transformIndexHtml(html) {
      return html.replace("frame-src 'none'", `frame-src ${getFrameSources(root, shipped)}`)
    },
    configureServer(server) {
      server.middlewares.use(createPluginFileServer(root, () => shipped))
    },
    generateBundle() {
      for (const plugin of shipped) {
        const from = join(root, 'plugins', plugin.folder)
        for (const file of getPluginFiles(from).keys()) {
          this.emitFile({
            type: 'asset',
            fileName: `plugin/${plugin.id}/${file}`,
            source: readFileSync(join(from, file)),
          })
        }
      }
    },
  }
}
