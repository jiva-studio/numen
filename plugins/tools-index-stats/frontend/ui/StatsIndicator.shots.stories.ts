/** The picture of the index stats in the title bar of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { fn } from 'storybook/test'
import { EMBEDDING } from '../fixtures/stats'
import StatsIndicator from './StatsIndicator.vue'
import { Open } from './StatsIndicator.stories'
import '../styles.css'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Index stats',
  component: StatsIndicator,
  parameters: { layout: 'fullscreen' },
  args: { stats: EMBEDDING, phase: 'ready', locale: 'en-US', onOpen: fn(), onClose: fn() },
} satisfies Meta<typeof StatsIndicator>

export default meta
type Story = StoryObj<typeof meta>

/** The item in the title bar of the window, with its popover open over the note. */
export const InTheWindow: Story = {
  ...Open,
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'title-status', notePath: 'Computation/Algorithmic entropy.md' },
    screenshot: [{ name: 'index' }],
  },
  render: (args) => ({
    components: { StatsIndicator },
    setup: () => ({ args }),
    template: '<StatsIndicator v-bind="args" />',
  }),
}
