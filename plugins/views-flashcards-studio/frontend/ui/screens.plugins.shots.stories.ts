/** The picture of a review in a tab of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Layers } from '@lucide/vue'
import { Reviewing } from './screens.manual.shots.stories'

const meta: Meta = {
  title: 'Screenshots/Desktop/Plugins/Flashcards Studio review',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/** The card answered in the flash cards window, the four ways of saying it under it. */
export const ReviewingInTheWindow: Story = {
  ...Reviewing,
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Review', icon: Layers },
      files: false,
      title: 'Flash Cards',
    },
    screenshot: [{ name: 'review' }],
  },
}
