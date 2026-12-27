import { fileURLToPath, URL } from 'node:url'
import type { StorybookConfig } from '@storybook/vue3-vite'

/**
 * The screens of the phone, staged where they are written. They are served by the Vite config
 * beside this file, not the page package's, which ships the plugins and serves the host modules.
 */
const config: StorybookConfig = {
  stories: ['../src/**/*.stories.ts'],
  addons: ['@storybook/addon-vitest'],
  tags: { behavior: { defaultFilterSelection: 'exclude' } },
  framework: {
    name: '@storybook/vue3-vite',
    options: {
      builder: { viteConfigPath: fileURLToPath(new URL('./vite.config.ts', import.meta.url)) },
    },
  },
}

export default config
