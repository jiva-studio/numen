import type { Preview } from '@storybook/vue3-vite'
import { configure } from 'storybook/test'
import { reachCheck, type Proof } from './check'
import { toolbar } from './toolbar'
import '../src/shared/tokens/theme.css'
import './preview.css'

// A story waits on a real browser drawing a frame, and two engines draw at
// once on one machine.
configure({ asyncUtilTimeout: 5_000 })

/**
 * The story the keyboard walk is proved against, and what it must find there.
 * The number is the whole of that story's tab order, counted in both engines,
 * so a walk that loses its way anywhere in it is short. Its stops are a row and
 * a field: WebKit on a mac takes Tab to neither a button nor a link.
 */
const PROOF: Proof = { story: 'components-common-content-tree--renaming', stops: 2 }

const preview: Preview = {
  parameters: {
    layout: 'fullscreen',
    controls: { matchers: { color: /(background|colou?r)$/i } },
    backgrounds: { disable: true },
    options: {
      storySort: { order: ['Components', 'Screens', 'Plugins', 'Screenshots'] },
    },
  },
  ...toolbar,
  afterEach: reachCheck(PROOF),
}

export default preview
