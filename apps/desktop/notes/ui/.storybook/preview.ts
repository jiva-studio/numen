import type { Preview } from '@storybook/vue3-vite'
import { reachCheck, type Proof } from '../../../../../libs/ui/components/.storybook/check'
import { sharedPreview } from '../../../../../libs/ui/components/.storybook/sharedPreview'
import '@numen/ui/styles.css'
import '@numen/workbench/styles.css'
import '@numen/plugin-manager'
import './preview.css'

/**
 * The story the keyboard walk is proved against. The number is the fewest stops
 * of its tab order in either engine: WebKit on macOS does not stop on buttons,
 * so WebKit finds ten stops there where Chromium finds twenty-six.
 */
const PROOF: Proof = {
  story: 'screens-desktop-settings-settings-tab--settings-in-groups',
  stops: 10,
}

const preview: Preview = {
  ...sharedPreview,
  loaders: [
    async () => {
      await document.fonts.ready
      return {}
    },
  ],
  afterEach: reachCheck(PROOF),
}

export default preview
