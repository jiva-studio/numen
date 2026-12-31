/** A row that is on or off: a tap anywhere on it turns it over. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { markRaw, ref, type Component } from 'vue'
import { Leaf } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import SwitchRow from './SwitchRow.vue'

interface Knobs {
  title: string
  icon?: Component
  detail: string
  isOn: boolean
  onChange?: (isOn: boolean) => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Switch row',
  component: SwitchRow,
  args: { title: 'Water at dawn', detail: '', isOn: false, onChange: fn() },
  render: (args) => ({
    components: { SwitchRow },
    setup: () => ({ args, isOn: ref(args.isOn) }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <SwitchRow v-model="isOn" :title="args.title" :icon="args.icon" :detail="args.detail"
          @update:model-value="args.onChange?.($event)" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap on the name turns the switch on. */
export const TurnsOnByItsName: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByText('Water at dawn'))
    await expect(args.onChange).toHaveBeenCalledWith(true)
    await expect(canvas.getByRole('switch')).toBeChecked()
  },
}

/** An icon before the name, which stays the only name of the switch. */
export const WithAnIcon: Story = {
  args: { icon: markRaw(Leaf) },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByRole('switch', { name: 'Water at dawn' })).toBeVisible()
  },
}

/** A quieter line under the name tells how far the work is. */
export const WithADetail: Story = { args: { detail: 'Watered 14 of 20 beds', isOn: true } }
