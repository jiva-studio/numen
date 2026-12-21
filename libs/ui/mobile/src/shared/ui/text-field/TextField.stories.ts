/** A line to type in: a name, or words to find. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, userEvent, within } from 'storybook/test'
import TextField from './TextField.vue'

interface Knobs {
  isSearch: boolean
}

const meta: Meta<Knobs> = {
  title: 'Phone/Text field',
  component: TextField,
  args: { isSearch: true },
  render: (args) => ({
    components: { TextField },
    setup: () => ({ args, text: ref('') }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <TextField v-model="text" label="Find a seed" placeholder="Find a seed" :is-search="args.isSearch" />
        <p data-testid="typed">{{ text }}</p>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** What is typed reaches the caller. */
export const TakesWords: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.type(canvas.getByRole('searchbox', { name: 'Find a seed' }), 'peas')
    await expect(canvas.getByTestId('typed')).toHaveTextContent('peas')
  },
}

/** A name to give, with no magnifier. */
export const AName: Story = { args: { isSearch: false } }
