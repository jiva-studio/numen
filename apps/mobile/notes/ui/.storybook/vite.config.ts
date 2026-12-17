import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { createStoryUtilitiesPlugin } from '../../../../../libs/plugin/sdk-ts/stories/.storybook/utilities'

const resolvePath = (path: string): string => fileURLToPath(new URL(path, import.meta.url))

/** The paths a story reaches the page and the core client by, as the page package's build does. */
export const storyAliases = {
  '@': resolvePath('../src'),
  '@numen/core-client/testing': resolvePath('../../../../../libs/core/client/src/testing/index.ts'),
  '@numen/core-client': resolvePath('../../../../../libs/core/client/src/index.ts'),
}

/** The Vue compiler, and the utilities of the plugin frontends a story mounts, as each plugin's own build carries them. */
export const createStoryPlugins = () => [vue(), createStoryUtilitiesPlugin(resolvePath('../../../../../plugins'))]

export default defineConfig({ plugins: createStoryPlugins(), resolve: { alias: storyAliases } })
