import type { Preview } from '@storybook/vue3-vite'
import { reachCheck, type Proof } from '../../components/.storybook/check'
import { sharedPreview } from '../../components/.storybook/sharedPreview'
import { DEFAULT_PHONE, PHONES } from './viewports'
import '@numen/ui/styles.css'
import '../src/styles.css'
import './preview.css'

/**
 * The story the keyboard walk is proved against, and what it must find there:
 * the avatar, the three views, the search button and the agent button.
 */
const PROOF: Proof = { story: 'components-phone-bar-floating-bar--a-floating-bar', stops: 6 }

const preview: Preview = {
  ...sharedPreview,
  parameters: { ...sharedPreview.parameters, viewport: { options: PHONES } },
  initialGlobals: { ...sharedPreview.initialGlobals, viewport: DEFAULT_PHONE },
  afterEach: reachCheck(PROOF),
}

export default preview
