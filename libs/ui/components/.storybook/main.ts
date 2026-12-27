import type { StorybookConfig } from '@storybook/vue3-vite'

/** The Storybook of a library. The Storybooks of the screens and of the plugins change what differs. */
const config: StorybookConfig = {
  stories: ['../src/**/*.stories.ts'],
  addons: ['@storybook/addon-docs', '@storybook/addon-vitest'],
  tags: { behavior: { defaultFilterSelection: 'exclude' } },
  framework: { name: '@storybook/vue3-vite', options: {} },
  storySorts: [{ order: ['Components', 'Screens', 'Plugins', 'Screenshots'] }],
}

export default config
