/** One thing to agree to in a sheet. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import CheckRow from './CheckRow.vue'

interface Knobs {
  title: string
  detail: string
  onChange?: (isChecked: boolean) => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Check row',
  component: CheckRow,
  args: { title: 'Water the south beds too', detail: '', onChange: fn() },
  render: (args) => ({
    components: { CheckRow },
    setup: () => ({ args, isChecked: ref(false) }),
    template: `
      <div style="padding: 1rem; max-inline-size: 22rem">
        <CheckRow v-model="isChecked" :title="args.title" :detail="args.detail"
          @update:model-value="args.onChange?.($event)" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap on the words checks the box. */
export const Checks: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByRole('checkbox', { name: 'Water the south beds too' })).not.toBeChecked()
    await userEvent.click(canvas.getByText('Water the south beds too'))
    await expect(canvas.getByRole('checkbox')).toBeChecked()
    await expect(args.onChange).toHaveBeenCalledWith(true)
  },
}

/** Words too long for one line wrap, with a quieter line under them. */
export const LongWords: Story = {
  args: {
    title: 'Полить грядки у южной стены, теплицу и рассаду на подоконнике',
    detail: 'The beds under the roof stay dry: the hose does not reach them.',
  },
}
