/** A row that holds a value: it opens what changes the value, or only shows it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG } from '@/shared/fixtures/prose'
import ValueRow from './ValueRow.vue'

interface Knobs {
  title: string
  detail: string
  value: string
  isStatic: boolean
  isMono: boolean
  isDetailWrapped: boolean
  onOpen?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Value row',
  component: ValueRow,
  args: { title: 'Watering', detail: '', value: 'Every day', isStatic: false, isMono: false, isDetailWrapped: false, onOpen: fn() },
  render: (args) => ({
    components: { ValueRow },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <ValueRow :title="args.title" :detail="args.detail" :value="args.value" :is-static="args.isStatic"
          :is-mono="args.isMono" :is-detail-wrapped="args.isDetailWrapped" @open="args.onOpen?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap on the row asks to open what changes its value. */
export const OpensItsValue: Story = {
  play: async ({ args, canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: /Watering/ }))
    await expect(args.onOpen).toHaveBeenCalledOnce()
  },
}

/** A code that is only shown: no button, the value in a fixed-width face. */
export const ShownOnly: Story = {
  args: { title: 'Seed code', detail: 'The same on every shed', value: '3A1F … 9B47', isStatic: true, isMono: true },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).queryByRole('button')).toBeNull()
  },
}

/** A value far too long is cut, and the name keeps its room. */
export const FarTooLong: Story = { args: { value: LONG } }

/** A line under the name far too long runs on over more lines when the row wraps it. */
export const WrappedLine: Story = { args: { detail: LONG, isDetailWrapped: true } }
