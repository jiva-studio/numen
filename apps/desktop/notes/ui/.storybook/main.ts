import type { StorybookConfig } from '@storybook/vue3-vite'
import shared from '../../../../../libs/ui/components/.storybook/main'

/**
 * The tabs this window adds to what the library draws, staged where they are
 * written. They reach the library the way the window does, through its build.
 */
const config: StorybookConfig = {
  ...shared,
  addons: ['@storybook/addon-vitest'],
}

export default config
