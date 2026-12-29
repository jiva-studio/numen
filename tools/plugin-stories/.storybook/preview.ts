import type { Preview } from '@storybook/vue3-vite'
import { reachCheck, type Proof } from '../../../libs/ui/components/.storybook/check'
import { sharedPreview } from '../../../libs/ui/components/.storybook/sharedPreview'
import { withWindowFrame } from './frame/frame'
import '@numen/ui/styles.css'
import '../../../libs/plugin/manager/src/styles.css'
import 'virtual:plugin-utilities.css'
import './preview.css'

/**
 * The story the plugins' walk is proved against. The number is the fewest stops
 * of its tab order in either engine: WebKit on macOS does not stop on buttons,
 * so WebKit finds four stops there where Chromium finds five.
 */
const PROOF: Proof = {
  story: 'components-common-controls-keyboard-walk--fields-and-a-button',
  stops: 4,
}

const preview: Preview = {
  ...sharedPreview,
  decorators: [withWindowFrame, ...sharedPreview.decorators],
  afterEach: reachCheck(PROOF),
}

export default preview
