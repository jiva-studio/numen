/**
 * How the phone's tests are run.
 *
 * A test runs in a document, so a component can be mounted and its rendered
 * output inspected. The build in `vite.config.ts` writes the page the WebView
 * loads and does not provide that.
 */
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      // Before '@numen/core-client', which would take this path as its own prefix.
      '@numen/core-client/testing': fileURLToPath(
        new URL('../../../../libs/core/client/src/testing/index.ts', import.meta.url),
      ),
      '@numen/core-client': fileURLToPath(
        new URL('../../../../libs/core/client/src/index.ts', import.meta.url),
      ),
    },
  },
  test: {
    name: 'unit',
    environment: 'jsdom',
    include: ['src/**/*.test.ts', 'scripts/**/*.test.ts'],
    // A test here waits on an import out of one install shared by every
    // package, which the default five seconds does not cover on a cold cache.
    testTimeout: 30_000,
  },
})
