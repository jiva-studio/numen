/** A row that holds a value: it opens what changes the value, or only shows it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG } from '@/shared/fixtures/prose'
import ValueRow from './ValueRow.vue'

interface Knobs {
  title: string
  detail: string
  code: string
  value: string
  isStatic: boolean
  isMono: boolean
  onOpen?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Value row',
  component: ValueRow,
  args: { title: 'Watering', detail: '', code: '', value: 'Every day', isStatic: false, isMono: false, onOpen: fn() },
  render: (args) => ({
    components: { ValueRow },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <ValueRow :title="args.title" :detail="args.detail" :code="args.code" :value="args.value" :is-static="args.isStatic"
          :is-mono="args.isMono" @open="args.onOpen?.()" />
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

/** A whole code under the name, in its lines, and its first and last group at the end. */
export const WithWholeCode: Story = {
  args: {
    title: 'Garden shed',
    detail: 'This shed',
    code: '3A1F 0C72 E5D8 41B6\n7F09 D2A4 6C13 9B47',
    value: '3A1F … 9B47',
    isStatic: true,
    isMono: true,
  },
}

/** A value far too long is cut, and the name keeps its room. */
export const FarTooLong: Story = { args: { value: LONG } }
