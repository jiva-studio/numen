import { fileURLToPath, URL } from 'node:url'
import type { StorybookConfig } from '@storybook/vue3-vite'
import vue from '@vitejs/plugin-vue'
import shared from '../../../libs/ui/components/.storybook/main'
import { createStoryUtilitiesPlugin } from './utilities.ts'

/**
 * A story drawn for a picture is served by `storybook dev`, which reads no
 * Vite config of the plugins: the Vue compiler and the utilities of the plugins
 * are given here, as `vitest.config.ts` gives them to a test run.
 */
const drawing = !process.env['VITEST']

const extendViteConfig: NonNullable<StorybookConfig['viteFinal']> = (config) => ({
  ...config,
  plugins: [
    ...(config.plugins ?? []),
    vue(),
    createStoryUtilitiesPlugin(fileURLToPath(new URL('../../../plugins', import.meta.url))),
  ],
})

/** The stories every plugin writes beside its frontend, and the story the keyboard walk is proved against. */
const config: StorybookConfig = {
  ...shared,
  stories: ['../../../plugins/*/frontend/**/*.stories.ts', '../src/**/*.stories.ts'],
  addons: ['@storybook/addon-vitest'],
  ...(drawing ? { viteFinal: extendViteConfig } : {}),
}

export default config
