import type { Preview } from '@storybook/vue3-vite'
import { reachCheck, type Proof } from '../../components/.storybook/check'
import { sharedPreview } from '../../components/.storybook/sharedPreview'
import { DEFAULT_PHONE, PHONES } from './viewports'
import '@numen/ui/styles.css'
import '../src/styles.css'
import './preview.css'

/**
 * The story the keyboard walk is proved against, and what it must find there.
 * The number is the whole of that story's tab order, counted in both engines.
 * Its stops are fields: WebKit on macOS does not stop on buttons.
 */
const PROOF: Proof = { story: 'components-phone-rows-text-field--four-fields', stops: 4 }

const preview: Preview = {
  ...sharedPreview,
  parameters: { ...sharedPreview.parameters, viewport: { options: PHONES } },
  initialGlobals: { ...sharedPreview.initialGlobals, viewport: DEFAULT_PHONE },
  afterEach: reachCheck(PROOF),
}

export default preview
