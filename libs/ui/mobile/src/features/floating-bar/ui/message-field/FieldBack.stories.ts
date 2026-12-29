/** Back at the start of a message field: a mark with no frame of its own. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import FieldBack from './FieldBack.vue'

interface Knobs {
  onPress?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Bar/Field back',
  component: FieldBack,
  args: { onPress: fn() },
  render: (args) => ({
    components: { FieldBack },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1rem">
        <FieldBack label="Back" @click="args.onPress?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** The mark is named by its label and pressed by a key. */
export const AFieldBack: Story = {
  play: async ({ args, canvasElement }) => {
    within(canvasElement).getByRole('button', { name: 'Back' }).focus()
    await userEvent.keyboard('{Enter}')
    await expect(args.onPress).toHaveBeenCalledOnce()
  },
}
