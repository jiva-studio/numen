// @vitest-environment node
/**
 * The plugin frontends the page package carries: a real build and a real dev server of a small page over plugin
 * folders made in a temporary folder.
 */
import {
  mkdtempSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
  existsSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, describe, expect, it } from 'vitest'
import { build, createServer, type ViteDevServer } from 'vite'
import { createShipPluginsPlugin, readShippedPlugins } from './shipPlugins'

const ORCHARD = { id: 'org.example.orchard', folder: 'views-orchard' }

const folders: string[] = []
const servers: ViteDevServer[] = []

afterEach(async () => {
  for (const server of servers.splice(0)) await server.close()
  for (const folder of folders.splice(0)) rmSync(folder, { recursive: true, force: true })
})

interface PluginFolder {
  readonly targets?: readonly string[]
  readonly isBuilt?: boolean
  readonly frameOrigins?: readonly string[]
}

function createRoot(plugin: PluginFolder = {}) {
  const root = mkdtempSync(join(tmpdir(), 'numen-ship-'))
  folders.push(root)
  const pluginDir = join(root, 'plugins', ORCHARD.folder)
  mkdirSync(pluginDir, { recursive: true })
  writeFileSync(
    join(pluginDir, 'manifest.json'),
    JSON.stringify({
      id: ORCHARD.id,
      name: 'Orchard',
      version: '1.0.0',
      targets: plugin.targets ?? ['desktop.notes', 'mobile.notes'],
      contributes: { frameOrigins: plugin.frameOrigins },
      frontend: {},
    }),
  )
  if (plugin.isBuilt ?? true) {
    mkdirSync(join(pluginDir, 'dist'))
    writeFileSync(join(pluginDir, 'dist', 'index.js'), 'export function activate() {}\n')
    writeFileSync(join(pluginDir, 'dist', 'styles.css'), '.orchard { display: block }\n')
  }
  const page = join(root, 'page')
  mkdirSync(page)
  writeFileSync(
    join(page, 'index.html'),
    '<!doctype html><script type="module" src="./main.js"></script>\n',
  )
  writeFileSync(join(page, 'main.js'), 'globalThis.shipped = import.meta.env.VITE_NUMEN_PLUGINS\n')
  return { root, page, pluginDir }
}

async function buildPage(root: string, page: string) {
  const outDir = join(root, 'out')
  await build({
    root: page,
    configFile: false,
    logLevel: 'silent',
    plugins: [createShipPluginsPlugin(root, [ORCHARD.folder])],
    build: { outDir, emptyOutDir: true },
  })
  return outDir
}

async function servePage(root: string, page: string) {
  const server = await createServer({
    root: page,
    configFile: false,
    logLevel: 'silent',
    plugins: [createShipPluginsPlugin(root, [ORCHARD.folder])],
    server: { host: '127.0.0.1', port: 0, hmr: false },
  })
  servers.push(server)
  await server.listen()
  const address = server.resolvedUrls?.local[0]
  if (address === undefined) throw new Error('the page server listens on no local address')
  return { server, address: address.replace(/\/$/, '') }
}

describe('readShippedPlugins', () => {
  it('names each plugin by the id of its manifest', () => {
    const { root } = createRoot()

    expect(readShippedPlugins(root, [ORCHARD.folder])).toStrictEqual([ORCHARD])
  })

  it('refuses a plugin that does not run on the phone', () => {
    const { root } = createRoot({ targets: ['desktop.notes'] })

    expect(() => readShippedPlugins(root, [ORCHARD.folder])).toThrow(/mobile\.notes/)
  })

  it('refuses a plugin whose frontend is not built', () => {
    const { root } = createRoot({ isBuilt: false })

    expect(() => readShippedPlugins(root, [ORCHARD.folder])).toThrow(/dist\/index\.js/)
  })
})

describe('createShipPluginsPlugin', () => {
  it('allows only the declared frame origins in the page policy', async () => {
    const origin = 'https://player.example'
    const { root, page } = createRoot({ frameOrigins: [origin, origin] })
    writeFileSync(
      join(page, 'index.html'),
      '<meta http-equiv="Content-Security-Policy" content="frame-src \'none\'; object-src \'none\'">',
    )
    const outDir = await buildPage(root, page)
    const html = readFileSync(join(outDir, 'index.html'), 'utf8')
    expect(html).toContain(`frame-src ${origin}; object-src 'none'`)
  })

  it.each(['https://*.example', 'http://player.example', 'https://player.example/path'])(
    'rejects the frame source %s',
    async (origin) => {
      const { root, page } = createRoot({ frameOrigins: [origin] })
      await expect(buildPage(root, page)).rejects.toThrow('invalid frame origin')
    },
  )

  it('ships lazy modules and fonts alongside the plugin entry', async () => {
    const { root, page, pluginDir } = createRoot()
    const files = ['dist/render.js', 'dist/fonts/math.woff2']
    mkdirSync(join(pluginDir, 'dist/fonts'))
    for (const file of files) writeFileSync(join(pluginDir, file), 'content')
    writeFileSync(join(pluginDir, 'dist/source.map'), 'source')

    const outDir = await buildPage(root, page)
    const shipped = join(outDir, 'plugin', ORCHARD.id)
    for (const file of files) expect(readFileSync(join(shipped, file), 'utf8')).toBe('content')
    expect(existsSync(join(shipped, 'dist/source.map'))).toBe(false)
  })

  it('puts the manifest, the bundle and the stylesheet of each plugin where the loader asks for them', async () => {
    const { root, page, pluginDir } = createRoot()

    const outDir = await buildPage(root, page)

    const shipped = join(outDir, 'plugin', ORCHARD.id)
    expect(readFileSync(join(shipped, 'manifest.json'), 'utf8')).toBe(
      readFileSync(join(pluginDir, 'manifest.json'), 'utf8'),
    )
    expect(readFileSync(join(shipped, 'dist', 'index.js'), 'utf8')).toBe(
      readFileSync(join(pluginDir, 'dist', 'index.js'), 'utf8'),
    )
    expect(readFileSync(join(shipped, 'dist', 'styles.css'), 'utf8')).toBe(
      readFileSync(join(pluginDir, 'dist', 'styles.css'), 'utf8'),
    )
  })

  it('builds the ids of the shipped plugins into the page', async () => {
    const { root, page } = createRoot()

    const outDir = await buildPage(root, page)

    const scripts = readdirSync(join(outDir, 'assets')).filter((name) => name.endsWith('.js'))
    const code = scripts
      .map((name) => readFileSync(join(outDir, 'assets', name), 'utf8'))
      .join('\n')
    expect(code).toContain(ORCHARD.id)
    expect(existsSync(join(outDir, 'plugin', ORCHARD.id))).toBe(true)
  })

  it('fails the build of a page that would carry a plugin that does not run on the phone', async () => {
    const { root, page } = createRoot({ targets: ['desktop.notes'] })

    await expect(buildPage(root, page)).rejects.toThrow(/mobile\.notes/)
  })
})

describe('createShipPluginsPlugin under the dev server', () => {
  it('serves lazy modules and fonts with their content types', async () => {
    const { root, page, pluginDir } = createRoot()
    writeFileSync(join(pluginDir, 'dist/render.js'), 'export const value = 1')
    writeFileSync(join(pluginDir, 'dist/math.woff2'), 'font')
    const { address } = await servePage(root, page)

    for (const [file, type] of [
      ['render.js', 'text/javascript'],
      ['math.woff2', 'font/woff2'],
    ]) {
      const answer = await fetch(`${address}/plugin/${ORCHARD.id}/dist/${file}`)
      expect(answer.headers.get('Content-Type')).toBe(type)
    }
  })

  it('serves the manifest, the bundle and the stylesheet of each plugin where the loader asks for them', async () => {
    const { root, page, pluginDir } = createRoot()
    const { address } = await servePage(root, page)

    for (const file of ['manifest.json', 'dist/index.js', 'dist/styles.css']) {
      const answer = await fetch(`${address}/plugin/${ORCHARD.id}/${file}`)
      expect(answer.status, file).toBe(200)
      expect(await answer.text(), file).toBe(readFileSync(join(pluginDir, file), 'utf8'))
    }
  })

  it('answers 404 for another file of the plugin folder and for a plugin it does not ship', async () => {
    const { root, page, pluginDir } = createRoot()
    writeFileSync(join(pluginDir, 'package.json'), '{"name":"orchard"}\n')
    const { address } = await servePage(root, page)

    for (const path of [
      `/plugin/${ORCHARD.id}/package.json`,
      '/plugin/org.example.meadow/manifest.json',
    ]) {
      const answer = await fetch(`${address}${path}`)
      expect(answer.status, path).toBe(404)
    }
  })

  it('serves the ids of the shipped plugins to the page', async () => {
    const { root, page } = createRoot()
    const { server } = await servePage(root, page)

    const main = await server.transformRequest('/main.js')

    expect(main?.code).toContain(ORCHARD.id)
  })

  it('refuses to start over a plugin whose frontend is not built', async () => {
    const { root, page } = createRoot({ isBuilt: false })

    await expect(servePage(root, page)).rejects.toThrow(/dist\/index\.js/)
  })
})
