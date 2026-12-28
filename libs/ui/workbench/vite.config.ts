import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import dts from 'vite-plugin-dts'
import { THEME_SWITCHING_OPTIONS, createLayeredStylesPlugin } from '@numen/ui/vite'

const src = fileURLToPath(new URL('./src', import.meta.url))

export default defineConfig({
  plugins: [
    vue(),
    tailwindcss(),
    createLayeredStylesPlugin(`${src}/styles.css`),
    dts({
      include: ['src', 'locales'],
      exclude: ['src/vite.ts', 'src/**/*.test.ts', 'src/**/*.stories.ts'],
      entryRoot: 'src',
      tsconfigPath: './tsconfig.lib.json',
    }),
  ],
  resolve: { alias: { '@': src } },
  css: { lightningcss: THEME_SWITCHING_OPTIONS },
  build: {
    lib: {
      entry: fileURLToPath(new URL('./src/index.ts', import.meta.url)),
      formats: ['es'],
      cssFileName: 'numen-shell',
    },
    rollupOptions: {
      // The window's Vue and the window's components: one copy of each in a page.
      external: ['vue', '@numen/ui'],
      output: {
        preserveModules: true,
        preserveModulesRoot: src,
        entryFileNames: (chunk) => `${chunk.name.replaceAll('node_modules/', 'vendor/')}.js`,
      },
    },
  },
})
