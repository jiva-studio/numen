/**
 * Plugin panes drawn in a real browser: a plugin host of the editor window with nothing but the tab
 * kinds, contexts made from the manifests of the plugins in the repository, and a tab of a kind
 * opened in its own app.
 */
import { createApp, h, nextTick, type App } from 'vue'
import {
  createPluginHost,
  NO_COMMANDS,
  NO_KINDS,
  NO_PLUGINS,
  NO_SLOTS,
  NO_TABS,
  NO_VAULT,
  NO_WINDOW,
  NO_WORK,
  type AnyTabKind,
} from '@numen/plugin-loader'
import type { Manifest } from '@numen/core-client'

const MANIFESTS = import.meta.glob<Manifest>('../../../../../plugins/*/manifest.json', {
  eager: true,
  import: 'default',
})

export function createPluginPanes() {
  const kinds = new Map<string, AnyTabKind>()
  const apps: App[] = []
  const host = createPluginHost({
    window: { ...NO_WINDOW, target: 'desktop.editor' },
    plugins: NO_PLUGINS,
    commands: NO_COMMANDS,
    slots: NO_SLOTS,
    kinds: {
      ...NO_KINDS,
      registerKind: (kind: AnyTabKind) => {
        kinds.set(kind.kind, kind)
        return () => kinds.delete(kind.kind)
      },
    },
    tabs: NO_TABS,
    vault: NO_VAULT,
    work: NO_WORK,
  })

  return {
    /** The context of the plugin in the folder of that name under `plugins/`. */
    createPluginContext: (folder: string) => {
      const manifest = MANIFESTS[`../../../../../plugins/${folder}/manifest.json`]
      if (!manifest) throw new Error(`no plugin folder ${folder}`)
      return host.lifecycle.createContext(manifest.id, manifest).plugin
    },
    /** A tab of the kind opened on the path, mounted in the body; the element it is mounted in. */
    openTab: async (kindId: string, path: string): Promise<HTMLElement> => {
      const kind = kinds.get(kindId)
      if (!kind) throw new Error(`no tab kind ${kindId} was registered`)
      const state = kind.open(path, `tab-${apps.length}`, undefined)
      const element = document.createElement('div')
      document.body.append(element)
      const app = createApp({ render: () => h(kind.pane, { state }) })
      apps.push(app)
      app.mount(element)
      for (let tick = 0; tick < 3; tick += 1) await nextTick()
      return element
    },
    /** Every tab opened unmounted, and the body emptied. */
    closeTabs: () => {
      for (const app of apps.splice(0)) app.unmount()
      document.body.replaceChildren()
    },
  }
}
