/** A box of several lines to type or paste in. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import TextArea from './TextArea.vue'

interface Knobs {
  onChange?: (text: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Text area',
  component: TextArea,
  args: { onChange: fn() },
  render: (args) => ({
    components: { TextArea },
    setup: () => ({ args, text: ref('') }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <TextArea v-model="text" label="Seeds to sow" placeholder="Seeds to sow"
          @update:model-value="args.onChange?.($event)" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A pasted list reaches the caller as it is, with no capital letter added. */
export const TakesAPastedList: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    const box = canvas.getByRole('textbox', { name: 'Seeds to sow' })
    await userEvent.click(box)
    await userEvent.paste('basil thyme sage\nchives dill fennel')
    await expect(args.onChange).toHaveBeenLastCalledWith('basil thyme sage\nchives dill fennel')
    await expect(box).toHaveAttribute('autocapitalize', 'off')
  },
}

/** Sentences: the phone helps with them, and the typing stops at the longest text. */
export const TakesSentences: Story = {
  render: () => ({
    components: { TextArea },
    setup: () => ({ text: ref('') }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <TextArea v-model="text" label="Notes on the bed" is-prose :max-length="12" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const box = within(canvasElement).getByRole('textbox', { name: 'Notes on the bed' })
    await userEvent.type(box, 'Dry after noon')
    await expect(box).toHaveValue('Dry after no')
    await expect(box).toHaveAttribute('autocapitalize', 'sentences')
  },
}
