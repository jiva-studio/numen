import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { createStoryUtilitiesPlugin } from '../../../../../libs/plugin/sdk-ts/stories/.storybook/utilities'

const at = (path: string): string => fileURLToPath(new URL(path, import.meta.url))

/** The paths a story reaches the page and the core client by, as the page package's build does. */
export const storyAliases = {
  '@': at('../src'),
  '@numen/core-client/testing': at('../../../../../libs/core/client/src/testing/index.ts'),
  '@numen/core-client': at('../../../../../libs/core/client/src/index.ts'),
}

/** The Vue compiler, and the utilities of the plugin frontends a story mounts, as each plugin's own build carries them. */
export const storyPlugins = () => [vue(), createStoryUtilitiesPlugin(at('../../../../../plugins'))]

export default defineConfig({ plugins: storyPlugins(), resolve: { alias: storyAliases } })
