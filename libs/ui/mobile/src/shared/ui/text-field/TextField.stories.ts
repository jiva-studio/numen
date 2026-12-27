/** A line to type in: a name, or words to find. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import TextField from './TextField.vue'

interface Knobs {
  isSearch: boolean
  onEnter?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Text field',
  component: TextField,
  args: { isSearch: true, onEnter: fn() },
  render: (args) => ({
    components: { TextField },
    setup: () => ({ args, text: ref('') }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <TextField v-model="text" label="Find a seed" placeholder="Find a seed" :is-search="args.isSearch"
          @enter="args.onEnter?.()" />
        <p data-testid="typed">{{ text }}</p>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** What is typed reaches the caller, and the return key is passed on. */
export const TakesWords: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.type(canvas.getByRole('searchbox', { name: 'Find a seed' }), 'peas{Enter}')
    await expect(canvas.getByTestId('typed')).toHaveTextContent('peas')
    await expect(args.onEnter).toHaveBeenCalledOnce()
  },
}

/** A name to give, with no magnifier. */
export const AName: Story = { args: { isSearch: false } }

/** Four fields under each other, one Tab apart. The keyboard walk of this Storybook is proved against it. */
export const FourFields: Story = {
  tags: ['behavior'],
  render: () => ({
    components: { TextField },
    setup: () => ({
      texts: ref<Record<string, string>>({ Name: 'Peas', Variety: '', Bed: 'North', Supplier: '' }),
    }),
    template: `
      <div style="display: grid; gap: 1rem; padding: 1rem; max-inline-size: 24rem">
        <TextField v-for="(_, label) in texts" :key="label" v-model="texts[label]" :label="label" :placeholder="label" />
      </div>
    `,
  }),
}
