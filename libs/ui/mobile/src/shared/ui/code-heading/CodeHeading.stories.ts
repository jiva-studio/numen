/** A code at the head of a page: an icon, its name, and the whole code. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Sprout } from '@lucide/vue'
import { expect, within } from 'storybook/test'
import CodeHeading from './CodeHeading.vue'

const meta = {
  title: 'Components/Phone/Pages/Code heading',
  component: CodeHeading,
  args: { icon: Sprout, title: 'Seed code', code: '3A1F 77C2 09BE 4D10\nE5A8 21F3 6C0D 9B47' },
} satisfies Meta<typeof CodeHeading>

export default meta
type Story = StoryObj<typeof meta>

/** The whole code is shown under its name. */
export const InFull: Story = {
  play: async ({ canvasElement }) => {
    const heading = within(canvasElement).getByRole('region', { name: 'Seed code' })
    await expect(heading).toHaveTextContent('3A1F 77C2 09BE 4D10')
    await expect(heading).toHaveTextContent('6C0D 9B47')
  },
}
