/** A seldom used action at the foot of a sheet, side by side with another. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Plus, Settings } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import SheetButton from './SheetButton.vue'

interface Knobs {
  onClick?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Sheet button',
  component: SheetButton,
  args: { onClick: fn() },
  render: (args) => ({
    components: { SheetButton },
    setup: () => ({ args, Plus, Settings }),
    template: `
      <div style="display: flex; gap: 0.5rem; padding: 1rem; max-inline-size: 22rem">
        <SheetButton label="Settings" :icon="Settings" @click="args.onClick?.()" />
        <SheetButton label="New vault" :icon="Plus" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Two actions side by side; a tap on one is passed on. */
export const ASheetButton: Story = {
  play: async ({ args, canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Settings' }))
    await expect(args.onClick).toHaveBeenCalledOnce()
  },
}
