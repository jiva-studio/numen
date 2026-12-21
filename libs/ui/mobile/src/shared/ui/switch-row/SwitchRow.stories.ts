/** A row that is on or off: a tap anywhere on it turns it over. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, userEvent, within } from 'storybook/test'
import SwitchRow from './SwitchRow.vue'

interface Knobs {
  title: string
  detail: string
  isOn: boolean
}

const meta: Meta<Knobs> = {
  title: 'Phone/Switch row',
  component: SwitchRow,
  args: { title: 'Water at dawn', detail: '', isOn: false },
  render: (args) => ({
    components: { SwitchRow },
    setup: () => ({ args, isOn: ref(args.isOn) }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <SwitchRow v-model="isOn" :title="args.title" :detail="args.detail" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap on the name turns the switch on. */
export const TurnsOnByItsName: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByText('Water at dawn'))
    await expect(canvas.getByRole('switch')).toBeChecked()
  },
}

/** A quieter line under the name tells how far the work is. */
export const WithADetail: Story = { args: { detail: 'Watered 14 of 20 beds', isOn: true } }
