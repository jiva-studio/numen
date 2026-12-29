/** A filled row of a card that does one thing, in the colour of a sheet button and tinted, and with awkward texts. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Sprout } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { ARABIC, LONG, UNBREAKABLE } from '@/shared/fixtures/prose'
import ActionRow from './ActionRow.vue'

interface Knobs {
  title: string
  detail: string
  isTinted: boolean
  onPress?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Action row',
  component: ActionRow,
  argTypes: { isTinted: { control: 'boolean' } },
  args: {
    title: 'Plant a bed',
    detail: 'Add the seeds to the plan of the garden',
    isTinted: false,
  },
  render: (args) => ({
    components: { ActionRow },
    setup: () => ({ args, Sprout }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <ActionRow :title="args.title" :detail="args.detail" :icon="Sprout" :is-tinted="args.isTinted" @click="args.onPress?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** The name and what the row does, in the colour of a sheet button. */
export const AnActionRow: Story = {}

/** A text far longer than the row. */
export const FarTooLong: Story = { args: { detail: LONG } }

/** A text with nothing to break at. */
export const Unbreakable: Story = { args: { detail: UNBREAKABLE } }

/** A text that is not Latin and runs from the right. */
export const RightToLeft: Story = { args: { title: ARABIC, detail: ARABIC } }

/** The row is named by its title, described by its detail, and pressed by a key. */
export const PressedByAKey: Story = {
  tags: ['behavior'],
  args: { onPress: fn() },
  play: async ({ args, canvasElement }) => {
    const row = within(canvasElement).getByRole('button', { name: 'Plant a bed' })
    await expect(row).toHaveAccessibleDescription('Add the seeds to the plan of the garden')
    row.focus()
    await userEvent.keyboard('{Enter}')
    await expect(args.onPress).toHaveBeenCalledOnce()
  },
}
