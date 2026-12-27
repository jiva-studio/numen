/**
 * What the Vitest configs of `libs/ui/workbench` and `libs/ui/mobile` share. Both import `@numen/ui`
 * through its build, the way an application does: run `npm run build` in `libs/ui/components` first.
 */
import { fileURLToPath, URL } from 'node:url'
import type { Alias } from 'vite'
import type { TestProjectInlineConfiguration } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import { storybookTest } from '@storybook/addon-vitest/vitest-plugin'
import { createLayeredStylesPlugin } from '../src/vite'
import { getStoryBrowser } from './browser'

const resolvePath = (path: string, from: string): string => fileURLToPath(new URL(path, from))

/** The aliases of the library whose Vitest config has the URL `root`. */
export const createLibraryAliases = (root: string): Alias[] => [
  { find: /^@\//, replacement: resolvePath('./src/', root) },
  {
    find: /^@numen\/ui\/styles\.css$/,
    replacement: resolvePath('../dist/numen-ui.css', import.meta.url),
  },
  { find: /^@numen\/ui$/, replacement: resolvePath('../dist/index.js', import.meta.url) },
]

/** The project that runs the stories of the library whose Vitest config has the URL `root`. */
export const createLibraryStoryProject = (root: string): TestProjectInlineConfiguration => ({
  plugins: [
    vue(),
    tailwindcss(),
    createLayeredStylesPlugin(resolvePath('./src/styles.css', root)),
    storybookTest({ configDir: resolvePath('./.storybook', root) }),
  ],
  resolve: { alias: createLibraryAliases(root) },
  test: { name: 'stories', testTimeout: 30_000, browser: getStoryBrowser() },
})
