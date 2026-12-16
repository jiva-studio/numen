/**
 * The host modules under the dev server. A request for `/sdk/<path>.js` is answered with the entry
 * `createHostModuleEntries` builds for it, which Vite transforms the way it transforms the page's own imports, so a
 * plugin bundle runs on the instances the page loaded: one Vue, one `@numen/ui`, one SDK.
 */
import type { Plugin } from 'vite'
import { hostModuleInputs } from '@numen/plugin-loader/vite'

/** The URL under which Vite serves a module whose id starts with the null byte of a virtual module. */
const VIRTUAL_MODULE_URL = '/@id/__x00__'

const HOST_MODULE_URLS: ReadonlyMap<string, string> = new Map(
  Object.entries(hostModuleInputs).map(([name, entry]) => [`/${name}.js`, VIRTUAL_MODULE_URL + entry]),
)

/** The Vite plugin that serves each host module to plugin bundles under the dev server. */
export function createHostModuleServer(): Plugin {
  return {
    name: 'numen-serve-host-modules',
    apply: 'serve',
    configureServer(server) {
      server.middlewares.use((req, _res, next) => {
        const entry = HOST_MODULE_URLS.get(new URL(req.url ?? '/', 'http://localhost').pathname)
        if (entry !== undefined) req.url = entry
        next()
      })
    },
  }
}
