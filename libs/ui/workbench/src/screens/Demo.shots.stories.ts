/**
 * The window the landing page opens with: the files with their tags, the plex of a note with the tags
 * under its notes and the references it writes and receives, the note beside it, and the agent. It is the
 * picture the first screen of the landing page shows, drawn over fixed example data.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import DemoWindow from './fixtures/demo/ui/DemoWindow.vue'

const meta: Meta = {
  title: 'Screenshots/Desktop/Landing/Demo',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/** The window with the note Entropy in front. */
export const Demo: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'window-demo', app: 'landing', width: 1440, height: 798 }],
  },
  render: () => ({
    components: { DemoWindow },
    template: '<div style="height: 100vh"><DemoWindow /></div>',
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByRole('img', { name: 'Plex' })).toBeVisible()
    await expect(canvasElement.querySelectorAll('.tag-dots').length).toBeGreaterThan(0)
    await expect(canvasElement.querySelectorAll('.plex__chip').length).toBeGreaterThan(0)
    await expect(
      canvasElement.querySelectorAll('[data-relation="reference"]').length,
    ).toBeGreaterThan(0)
  },
}
