import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { THEME_SWITCHING_OPTIONS } from '@numen/ui/vite'
import {
  createHostModuleEntries,
  getEntryFileName,
  hostModuleInputs,
} from '@numen/plugin-host/vite'
import { createShipPluginsPlugin } from './scripts/shipPlugins'
import { createHostModuleServer } from './scripts/serveHostModules'

/** The folders under `plugins/` whose frontends the page package carries. */
const SHIPPED_PLUGINS = [
  'views-plex-graph',
  'notes',
  'editor-tables',
  'editor-images',
  'editor-mermaid',
  'editor-math',
  'editor-callouts',
  'editor-embeds',
  'editor-web-embeds',
  'tools-taxonomy',
  'tools-history',
]

export default defineConfig({
  plugins: [
    vue(),
    createHostModuleEntries(),
    createHostModuleServer(),
    createShipPluginsPlugin(
      fileURLToPath(new URL('../../../..', import.meta.url)),
      SHIPPED_PLUGINS,
    ),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@numen/core-client': fileURLToPath(
        new URL('../../../../libs/core/client/src/index.ts', import.meta.url),
      ),
      '@numen/core-locales': fileURLToPath(
        new URL('../../../../libs/core/kernel/internal/adapterlib/locales', import.meta.url),
      ),
    },
  },
  css: { lightningcss: THEME_SWITCHING_OPTIONS },
  build: {
    outDir: 'dist',
    rollupOptions: {
      input: {
        index: fileURLToPath(new URL('./index.html', import.meta.url)),
        ...hostModuleInputs,
      },
      // A host module keeps every export, and the page and the plugins share its one instance.
      preserveEntrySignatures: 'strict',
      output: { entryFileNames: getEntryFileName },
    },
  },
})
