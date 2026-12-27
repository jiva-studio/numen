/** The picture of the version chip in the title bar of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { UPDATE } from '../fixtures/update'
import UpdateIndicator from './UpdateIndicator.vue'
import { Available } from './UpdateIndicator.stories'
import '../styles.css'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Update Notifier',
  component: UpdateIndicator,
  parameters: { layout: 'fullscreen' },
  args: { version: '2026.11.2', update: UPDATE, platform: 'linux' },
} satisfies Meta<typeof UpdateIndicator>

export default meta
type Story = StoryObj<typeof meta>

/** The chip in the title bar of the window while an update waits, its tooltip shown. */
export const InTheWindow: Story = {
  ...Available,
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'title-status', notePath: 'Physics/Heat death.md' },
    screenshot: [{ name: 'update' }],
  },
  render: (args) => ({
    components: { UpdateIndicator },
    setup: () => ({ args }),
    template: '<UpdateIndicator v-bind="args" />',
  }),
}
