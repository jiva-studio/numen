import type { Preview } from '@storybook/vue3-vite'
import { reachCheck, type Proof } from '../../components/.storybook/check'
import { sharedPreview } from '../../components/.storybook/sharedPreview'
import '@numen/ui/styles.css'
import '../src/styles.css'
import '../src/features/window-frame/tokens/frame.css'
import './preview.css'

/**
 * The story the keyboard walk is proved against, and what it must find there.
 * The number is the whole of that story's tab order, counted in both engines,
 * so a walk that loses its way anywhere in it is short.
 */
const PROOF: Proof = { story: 'components-desktop-workspace-layout--crowded', stops: 7 }

const preview: Preview = { ...sharedPreview, afterEach: reachCheck(PROOF) }

export default preview
