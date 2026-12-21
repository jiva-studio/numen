/** A box of several lines to type or paste in. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, userEvent, within } from 'storybook/test'
import TextArea from './TextArea.vue'

const meta: Meta = {
  title: 'Phone/Text area',
  component: TextArea,
  render: () => ({
    components: { TextArea },
    setup: () => ({ text: ref('') }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <TextArea v-model="text" label="Seeds to sow" placeholder="Seeds to sow" />
        <p data-testid="typed">{{ text }}</p>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj

/** A pasted list reaches the caller as it is, with no capital letter added. */
export const TakesAPastedList: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const box = canvas.getByRole('textbox', { name: 'Seeds to sow' })
    await userEvent.click(box)
    await userEvent.paste('basil thyme sage\nchives dill fennel')
    await expect(box).toHaveValue('basil thyme sage\nchives dill fennel')
    await expect(box).toHaveAttribute('autocapitalize', 'off')
  },
}
