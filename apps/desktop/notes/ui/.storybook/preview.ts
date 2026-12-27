import type { Preview } from '@storybook/vue3-vite'
import { configure } from 'storybook/test'
import '@numen/ui/styles.css'
import '@numen/workbench/styles.css'
import '@numen/plugin-manager'
import './preview.css'

// A story waits on a real browser drawing a frame, and two engines draw at
// once on one machine.
configure({ asyncUtilTimeout: 5_000 })

const preview: Preview = {
  loaders: [
    async () => {
      await document.fonts.ready
      return {}
    },
  ],
  parameters: {
    layout: 'fullscreen',
    backgrounds: { disable: true },
    options: {
      storySort: { order: ['Components', 'Screens', 'Plugins', 'Screenshots'] },
    },
  },
  decorators: [
    (story, context) => {
      const theme = context.globals['theme'] === 'dark' ? 'dark' : 'light'
      document.documentElement.style.colorScheme = theme
      document.documentElement.dataset['theme'] = theme
      return { components: { story }, template: '<story />' }
    },
  ],
  globalTypes: {
    theme: {
      description: 'Light or dark, as the viewer would see it',
      toolbar: {
        title: 'Theme',
        icon: 'circlehollow',
        items: [
          { value: 'light', icon: 'sun', title: 'Light' },
          { value: 'dark', icon: 'moon', title: 'Dark' },
        ],
        dynamicTitle: true,
      },
    },
  },
  initialGlobals: { theme: 'light' },
}

export default preview
