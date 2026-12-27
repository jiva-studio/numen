import { fileURLToPath, URL } from 'node:url'
import { coverageConfigDefaults, defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { UNIT_TESTS } from '@numen/ui/vitest'
import tailwindcss from '@tailwindcss/vite'
import { storybookTest } from '@storybook/addon-vitest/vitest-plugin'
import { createLayeredStylesPlugin } from '@numen/ui/vite'
import { getStoryBrowser } from '../components/.storybook/browser'

const src = fileURLToPath(new URL('./src', import.meta.url))

/**
 * The library imports `@numen/ui` through its build, the way an application
 * does: run `npm run build` in `libs/ui/components` first.
 */
const alias = [
  { find: /^@\//, replacement: `${src}/` },
  {
    find: /^@numen\/ui\/styles\.css$/,
    replacement: fileURLToPath(new URL('../components/dist/numen-ui.css', import.meta.url)),
  },
  {
    find: /^@numen\/ui$/,
    replacement: fileURLToPath(new URL('../components/dist/index.js', import.meta.url)),
  },
]

export default defineConfig({
  test: {
    coverage: {
      include: ['src/**'],
      exclude: [...coverageConfigDefaults.exclude, '**/*.stories.ts', 'src/**/fixtures/**'],
      reporter: ['text-summary'],
    },
    projects: [
      {
        plugins: [vue()],
        resolve: { alias },
        test: {
          name: 'unit',
          ...UNIT_TESTS,
          include: ['src/**/*.test.ts'],
          testTimeout: 30_000,
        },
      },
      {
        plugins: [
          vue(),
          tailwindcss(),
          createLayeredStylesPlugin(`${src}/styles.css`),
          storybookTest({
            configDir: fileURLToPath(new URL('./.storybook', import.meta.url)),
          }),
        ],
        resolve: { alias },
        test: {
          name: 'stories',
          testTimeout: 30_000,
          browser: getStoryBrowser(),
        },
      },
    ],
  },
})
