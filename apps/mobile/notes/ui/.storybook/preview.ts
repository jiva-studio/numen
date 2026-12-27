import type { Preview } from '@storybook/vue3-vite'
import { reachCheck, type Proof } from '../../../../../libs/ui/components/.storybook/check'
import { sharedPreview } from '../../../../../libs/ui/components/.storybook/sharedPreview'
import { DEFAULT_PHONE, PHONES } from '../../../../../libs/ui/mobile/.storybook/viewports'
import '@numen/ui/styles.css'
import '@numen/mobile-ui/styles.css'
import 'virtual:plugin-utilities.css'
import './preview.css'

/**
 * The story the keyboard walk is proved against. The number is the fewest stops
 * of its tab order in either engine: WebKit on macOS does not stop on buttons,
 * so it finds the twelve of the plex where Chromium finds eighteen.
 */
const PROOF: Proof = { story: 'screens-phone-home-home-screen--a-phone', stops: 12 }

const preview: Preview = {
  ...sharedPreview,
  parameters: { ...sharedPreview.parameters, viewport: { options: PHONES } },
  initialGlobals: { ...sharedPreview.initialGlobals, viewport: DEFAULT_PHONE },
  afterEach: reachCheck(PROOF),
}

export default preview
