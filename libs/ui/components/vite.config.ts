import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import dts from 'vite-plugin-dts'
import { Features } from 'lightningcss'

export default defineConfig({
  plugins: [
    vue(),
    tailwindcss(),
    dts({
      include: ['src', 'locales'],
      exclude: ['src/vite.ts', 'src/vitest*.ts', 'src/**/*.test.ts', 'src/**/*.stories.ts'],
      entryRoot: 'src',
    }),
  ],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  // `light-dark()` stays as written: the window chooses a half with `color-scheme`, which the
  // lowered form does not read.
  css: { lightningcss: { exclude: Features.LightDark } },
  build: {
    lib: {
      entry: fileURLToPath(new URL('./src/index.ts', import.meta.url)),
      formats: ['es'],
      cssFileName: 'numen-ui',
    },
    // Vue is the host application's, not ours; two copies of it in one page
    // is a broken application, not a large bundle.
    rollupOptions: {
      external: ['vue'],
      // One file per module, so a window linking a handful of components is
      // not handed every other module along with them.
      output: {
        preserveModules: true,
        preserveModulesRoot: fileURLToPath(new URL('./src', import.meta.url)),
        // A dependency emitted as its own file is placed under `vendor/`. With rollup's
        // default path, the path contains `node_modules`, and a test runner
        // treats that as a package to load outside the bundle, which
        // supplies the page a second Vue and breaks every render.
        entryFileNames: (chunk) => `${chunk.name.replaceAll('node_modules/', 'vendor/')}.js`,
      },
    },
  },
})
