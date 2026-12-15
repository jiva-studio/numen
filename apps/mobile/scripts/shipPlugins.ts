/**
 * The plugin frontends the page package carries. Each is copied from its built folder to the paths the plugin loader
 * fetches (`plugin/<id>/manifest.json`, `plugin/<id>/dist/index.js`, `plugin/<id>/dist/styles.css`), and the page is
 * told their ids through `import.meta.env.VITE_NUMEN_PLUGINS`.
 */
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import type { Plugin } from 'vite'

const PHONE_TARGET = 'mobile.app'

export interface ShippedPlugin {
  readonly id: string
  readonly folder: string
}

interface PluginManifest {
  readonly id: string
  readonly targets?: readonly string[]
}

const readManifest = (root: string, folder: string): PluginManifest =>
  JSON.parse(readFileSync(join(root, 'plugins', folder, 'manifest.json'), 'utf8')) as PluginManifest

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

/** The Vite plugin that puts the plugins in `folders` of `root/plugins` into the built page. */
export function createShipPluginsPlugin(root: string, folders: readonly string[]): Plugin {
  let shipped: ShippedPlugin[] = []
  return {
    name: 'numen-ship-plugins',
    apply: 'build',
    config: () => {
      shipped = readShippedPlugins(root, folders)
      const ids = JSON.stringify(shipped.map((plugin) => plugin.id))
      return { define: { 'import.meta.env.VITE_NUMEN_PLUGINS': JSON.stringify(ids) } }
    },
    generateBundle() {
      for (const plugin of shipped) {
        const from = join(root, 'plugins', plugin.folder)
        const files = ['manifest.json', 'dist/index.js', 'dist/styles.css']
        for (const file of files) {
          if (!existsSync(join(from, file))) continue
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
