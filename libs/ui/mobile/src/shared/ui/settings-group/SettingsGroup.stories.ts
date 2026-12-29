/** A settings group: rows of a value, a switch and a choice on one card under a heading. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, within } from 'storybook/test'
import { ChoiceRow } from '../choice-row'
import { SwitchRow } from '../switch-row'
import { ValueRow } from '../value-row'
import SettingsGroup from './SettingsGroup.vue'

interface Knobs {
  title: string
  note: string
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Settings group',
  component: SettingsGroup,
  args: { title: 'Garden shed', note: '' },
  render: (args) => ({
    components: { SettingsGroup, ValueRow, SwitchRow, ChoiceRow },
    setup: () => ({ args, isOn: ref(true) }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <SettingsGroup :title="args.title" :note="args.note">
          <ValueRow title="Seeds" value="12" />
          <SwitchRow v-model="isOn" title="Water at dawn" />
          <ChoiceRow title="Spades" is-current />
        </SettingsGroup>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Three kinds of rows under a heading. */
export const AGroup: Story = {
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByRole('heading', { name: 'Garden shed' })).toBeVisible()
  },
}

/** A group with no heading draws none. */
export const Untitled: Story = {
  args: { title: '' },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).queryByRole('heading')).toBeNull()
  },
}

/** A note under the card explains its rows. */
export const WithANote: Story = {
  args: { note: 'Seeds are counted at dawn, before the shed is opened.' },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByText(/^Seeds are counted at dawn/)).toBeVisible()
  },
}
