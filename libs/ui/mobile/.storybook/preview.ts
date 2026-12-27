import type { Preview } from '@storybook/vue3-vite'
import { configure } from 'storybook/test'
// The one keyboard walk and the one toolbar, where they are written.
import { reachCheck, type Proof } from '../../components/.storybook/check'
import { toolbar } from '../../components/.storybook/toolbar'
import { DEFAULT_PHONE, PHONES } from './viewports'
import '@numen/ui/styles.css'
import '../src/styles.css'
import './preview.css'

// A story waits on a real browser drawing a frame, and two engines draw at
// once on one machine.
configure({ asyncUtilTimeout: 5_000 })

/**
 * The story the keyboard walk is proved against, and what it must find there:
 * the avatar, the three views, the search button and the agent button.
 */
const PROOF: Proof = { story: 'components-phone-bar-floating-bar--a-floating-bar', stops: 6 }

const preview: Preview = {
  parameters: {
    layout: 'fullscreen',
    controls: { matchers: { color: /(background|colou?r)$/i } },
    backgrounds: { disable: true },
    options: {
      storySort: { order: ['Components', 'Screens', 'Plugins', 'Screenshots'] },
    },
    viewport: { options: PHONES },
  },
  ...toolbar,
  initialGlobals: { ...toolbar.initialGlobals, viewport: DEFAULT_PHONE },
  afterEach: reachCheck(PROOF),
}

export default preview
