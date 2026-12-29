/** A row that holds a value: it opens what changes the value, or only shows it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { markRaw, type Component } from 'vue'
import { Leaf } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG } from '@/shared/fixtures/prose'
import ValueRow from './ValueRow.vue'

interface Knobs {
  title: string
  icon?: Component
  detail: string
  value: string
  valueDetail: string
  isStatic: boolean
  isBusy?: boolean
  isMono: boolean
  onOpen?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Value row',
  component: ValueRow,
  args: {
    title: 'Watering',
    detail: '',
    value: 'Every day',
    valueDetail: '',
    isStatic: false,
    isMono: false,
    onOpen: fn(),
  },
  render: (args) => ({
    components: { ValueRow },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <ValueRow :title="args.title" :icon="args.icon" :detail="args.detail" :value="args.value"
          :value-detail="args.valueDetail" :is-static="args.isStatic" :is-mono="args.isMono" :is-busy="args.isBusy" busy-label="Watering" @open="args.onOpen?.()" />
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

/** A value with a quieter line of its own, such as what a price is for. */
export const TwoLinesAtTheEnd: Story = {
  args: {
    title: 'Seed box',
    detail: '12 kinds, 200 seeds',
    value: '14,00 €',
    valueDetail: 'per season',
  },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByText('14,00 €')).toBeVisible()
    await expect(within(canvasElement).getByText('per season')).toBeVisible()
  },
}

/** A code that is only shown: no button, the value in a fixed-width face. */
export const ShownOnly: Story = {
  args: {
    title: 'Seed code',
    detail: 'The same on every shed',
    value: '3A1F … 9B47',
    isStatic: true,
    isMono: true,
  },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).queryByRole('button')).toBeNull()
  },
}

/** An icon before the name, which stays the only name of the row. */
export const WithAnIcon: Story = {
  args: { icon: markRaw(Leaf) },
  play: async ({ canvasElement }) => {
    await expect(
      within(canvasElement).getByRole('button', { name: 'Watering Every day' }),
    ).toBeVisible()
  },
}

/** A value far too long is cut, and the name keeps its room. */
export const FarTooLong: Story = { args: { value: LONG } }

/** A busy row turns a spinner in the place of its value. */
export const Busy: Story = { args: { isBusy: true, isStatic: true } }
