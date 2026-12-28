/**
 * How the phone's tests are run.
 *
 * A unit test runs in a document, so a component can be mounted and its rendered
 * output inspected. A story runs in a real browser, with the Vite config of the
 * stories. The build in `vite.config.ts` writes the page the WebView loads and
 * does not provide either.
 */
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { storybookTest } from '@storybook/addon-vitest/vitest-plugin'
import { UNIT_TESTS } from '@numen/ui/vitest'
import { getStoryBrowser } from '../../../../libs/ui/components/.storybook/browser'
import { storyAliases, createStoryPlugins } from './.storybook/vite.config'

export default defineConfig({
  test: {
    projects: [
      {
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
            '@numen/core-locales': fileURLToPath(
              new URL('../../../../libs/core/kernel/internal/adapterlib/locales', import.meta.url),
            ),
          },
        },
        test: {
          name: 'unit',
          ...UNIT_TESTS,
          include: ['src/**/*.test.ts'],
          // A test here waits on an import out of one install shared by every
          // package, which the default five seconds does not cover on a cold cache.
          testTimeout: 30_000,
        },
      },
      {
        // The scripts run in Node, and the bundler they call takes objects of Node's own realm only.
        test: {
          name: 'scripts',
          environment: 'node',
          include: ['scripts/**/*.test.ts'],
          testTimeout: 30_000,
        },
      },
      {
        plugins: [
          ...createStoryPlugins(),
          storybookTest({ configDir: fileURLToPath(new URL('./.storybook', import.meta.url)) }),
        ],
        resolve: { alias: storyAliases },
        test: {
          name: 'stories',
          testTimeout: 30_000,
          browser: getStoryBrowser(),
        },
      },
    ],
  },
})
