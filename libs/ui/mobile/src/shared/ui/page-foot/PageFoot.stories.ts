/** The floating foot: Back, and the actions of the page beside it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { markRaw } from 'vue'
import { Check, Copy, Plus, Share } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import PageFoot from './PageFoot.vue'

const meta = {
  title: 'Components/Phone/Pages/Page foot',
  component: PageFoot,
  args: {
    backLabel: 'Back',
    actions: [{ id: 'bed', label: 'New bed', text: 'New bed', icon: markRaw(Plus) }],
    onBack: fn(),
    onAct: fn(),
  },
  decorators: [() => ({ template: '<div style="position: relative; block-size: 100dvh"><story /></div>' })],
} satisfies Meta<typeof PageFoot>

export default meta
type Story = StoryObj<typeof meta>

/** Back and the action are passed on. */
export const GoesBackAndActs: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Back' }))
    await userEvent.click(canvas.getByRole('button', { name: 'New bed' }))
    await expect(args.onBack).toHaveBeenCalledOnce()
    await expect(args.onAct).toHaveBeenCalledWith('bed')
  },
}

/** Two round buttons named by their labels, and a pill. */
export const SeveralActions: Story = {
  args: {
    actions: [
      { id: 'share', label: 'Share the list', icon: markRaw(Share) },
      { id: 'copy', label: 'Copy the list', icon: markRaw(Copy) },
      { id: 'sown', label: 'Sown', text: 'Sown', icon: markRaw(Check) },
    ],
  },
  play: async ({ args, canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Copy the list' }))
    await expect(args.onAct).toHaveBeenCalledWith('copy')
  },
}

/** Back alone. */
export const BackOnly: Story = { args: { actions: [] } }
