/** The picture of a preset in the manual and on the landing page. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { renderPreset, type Knobs } from '../fixtures/presetTab'
import PresetTab from './PresetTab.vue'

const meta: Meta<Knobs> = {
  title: 'Screenshots/Desktop/Manual/Preset',
  component: PresetTab,
  parameters: { layout: 'fullscreen' },
  args: { place: 2, goal: 'minutes', isWaiting: false, isHonest: true },
  render: renderPreset,
}

export default meta
type Story = StoryObj<Knobs>

/** The tab with a curve response already rendered. */
export const APreset: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'preset', app: 'docs' },
      { name: 'window-preset', app: 'landing', width: 1180, height: 640 },
    ],
  },
}
