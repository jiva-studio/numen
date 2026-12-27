/**
 * The preview settings every Storybook of the repository shares. Each adds its own styles, and what
 * only it needs: the phones, the window frame, the story its keyboard walk is proved against.
 */
import type { Preview } from '@storybook/vue3-vite'
import { configure } from 'storybook/test'
import { toolbar } from './toolbar'

// A story waits on a real browser drawing a frame, which a loaded machine draws late.
configure({ asyncUtilTimeout: 5_000 })

export const sharedPreview = {
  parameters: {
    layout: 'fullscreen',
    controls: { matchers: { color: /(background|colou?r)$/i } },
    backgrounds: { disable: true },
  },
  ...toolbar,
} satisfies Preview
