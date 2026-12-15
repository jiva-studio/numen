// @vitest-environment node
/**
 * The plugin frontends the page package carries: a real build of a small page over plugin folders made in a
 * temporary folder.
 */
import { mkdtempSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync, existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, describe, expect, it } from 'vitest'
import { build } from 'vite'
import { readShippedPlugins, shipPlugins } from './shipPlugins'

const ORCHARD = { id: 'org.example.orchard', folder: 'views-orchard' }

const folders: string[] = []

afterEach(() => {
  for (const folder of folders.splice(0)) rmSync(folder, { recursive: true, force: true })
})

interface PluginFolder {
  readonly targets?: readonly string[]
  readonly isBuilt?: boolean
}

/** A repository root with one plugin folder, and a page that names what the build gives it. */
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
      targets: plugin.targets ?? ['desktop.editor', 'mobile.app'],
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
  writeFileSync(join(page, 'index.html'), '<!doctype html><script type="module" src="./main.js"></script>\n')
  writeFileSync(join(page, 'main.js'), 'globalThis.shipped = import.meta.env.VITE_NUMEN_PLUGINS\n')
  return { root, page, pluginDir }
}

async function buildPage(root: string, page: string) {
  const outDir = join(root, 'out')
  await build({
    root: page,
    configFile: false,
    logLevel: 'silent',
    plugins: [shipPlugins(root, [ORCHARD.folder])],
    build: { outDir, emptyOutDir: true },
  })
  return outDir
}

describe('readShippedPlugins', () => {
  it('names each plugin by the id of its manifest', () => {
    const { root } = createRoot()

    expect(readShippedPlugins(root, [ORCHARD.folder])).toStrictEqual([ORCHARD])
  })

  it('refuses a plugin that does not run on the phone', () => {
    const { root } = createRoot({ targets: ['desktop.editor'] })

    expect(() => readShippedPlugins(root, [ORCHARD.folder])).toThrow(/mobile\.app/)
  })

  it('refuses a plugin whose frontend is not built', () => {
    const { root } = createRoot({ isBuilt: false })

    expect(() => readShippedPlugins(root, [ORCHARD.folder])).toThrow(/dist\/index\.js/)
  })
})

describe('shipPlugins', () => {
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

  it('tells the page the ids of the plugins it carries', async () => {
    const { root, page } = createRoot()

    const outDir = await buildPage(root, page)

    const scripts = readdirSync(join(outDir, 'assets')).filter((name) => name.endsWith('.js'))
    const code = scripts.map((name) => readFileSync(join(outDir, 'assets', name), 'utf8')).join('\n')
    expect(code).toContain(ORCHARD.id)
    expect(existsSync(join(outDir, 'plugin', ORCHARD.id))).toBe(true)
  })

  it('fails the build of a page that would carry a plugin that does not run on the phone', async () => {
    const { root, page } = createRoot({ targets: ['desktop.editor'] })

    await expect(buildPage(root, page)).rejects.toThrow(/mobile\.app/)
  })
})
