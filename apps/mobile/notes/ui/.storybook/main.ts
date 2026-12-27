import { fileURLToPath, URL } from 'node:url'
import type { StorybookConfig } from '@storybook/vue3-vite'
import shared from '../../../../../libs/ui/components/.storybook/main'

/**
 * The screens of the phone, staged where they are written. They are served by the Vite config
 * beside this file, not the page package's, which ships the plugins and serves the host modules.
 */
const config: StorybookConfig = {
  ...shared,
  addons: ['@storybook/addon-vitest'],
  framework: {
    name: '@storybook/vue3-vite',
    options: {
      builder: { viteConfigPath: fileURLToPath(new URL('./vite.config.ts', import.meta.url)) },
    },
  },
}

export default config
