import type { Preview } from '@storybook/vue3-vite'
import { configure } from 'storybook/test'
// The one toolbar and the phones, where they are written.
import { toolbar } from '../../../../../libs/ui/components/.storybook/toolbar'
import { DEFAULT_PHONE, PHONES } from '../../../../../libs/ui/mobile/.storybook/viewports'
import '@numen/ui/styles.css'
import '@numen/mobile-ui/styles.css'
import 'virtual:plugin-utilities.css'
import './preview.css'

// A story waits on a real browser drawing a frame, and two engines draw at
// once on one machine.
configure({ asyncUtilTimeout: 5_000 })

const preview: Preview = {
  parameters: {
    layout: 'fullscreen',
    backgrounds: { disable: true },
    options: {
      storySort: { order: ['Components', 'Screens', 'Plugins', 'Screenshots'] },
    },
    viewport: { options: PHONES },
  },
  ...toolbar,
  initialGlobals: { ...toolbar.initialGlobals, viewport: DEFAULT_PHONE },
}

export default preview
