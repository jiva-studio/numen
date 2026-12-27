import type { Preview } from '@storybook/vue3-vite'
import { reachCheck, type Proof } from '../../../../ui/components/.storybook/check'
import { sharedPreview } from '../../../../ui/components/.storybook/sharedPreview'
import { withWindowFrame } from './frame/frame'
import '@numen/ui/styles.css'
import 'virtual:plugin-utilities.css'
import './preview.css'

/**
 * The story the plugins' walk is proved against. The number is the fewest stops
 * of its tab order in either engine: WebKit on macOS does not stop on buttons,
 * so WebKit finds six stops there where Chromium finds seven.
 */
const PROOF: Proof = { story: 'plugins-flashcards-studio-card--what-is-wrong-with-it', stops: 6 }

const preview: Preview = {
  ...sharedPreview,
  decorators: [withWindowFrame, ...sharedPreview.decorators],
  afterEach: reachCheck(PROOF),
}

export default preview
