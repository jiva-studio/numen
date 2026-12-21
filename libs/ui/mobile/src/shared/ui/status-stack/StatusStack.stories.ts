/**
 * What does not work, stacked: a tap on a card opens it, the close control dismisses it, "+N more" spreads the stack
 * in place and Show less gathers it.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import StatusStack from './StatusStack.vue'
import type { StackedStatus } from './StatusStack.types'

const ITEMS: readonly StackedStatus[] = [
  { id: 'pump', title: 'The pump stopped', detail: 'The beds are not watered', tone: 'alarm' },
  { id: 'seeds', title: 'Seeds run low', detail: 'Order more before March', tone: 'caution' },
  { id: 'gate', title: 'The gate is open', detail: '', tone: 'caution' },
]

interface Knobs {
  count: number
  isSpread: boolean
  onOpen?: (id: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Status stack',
  component: StatusStack,
  args: { count: 3, isSpread: false, onOpen: fn() },
  render: (args) => ({
    components: { StatusStack },
    setup: () => {
      const items = ref(ITEMS.slice(0, args.count))
      const isSpread = ref(args.isSpread)
      const dismiss = (id: string) => {
        items.value = items.value.filter((one) => one.id !== id)
      }
      const moreLabel = (count: number) => `+${count} more`
      return { args, items, isSpread, dismiss, moreLabel }
    },
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <StatusStack v-model:spread="isSpread" :items="items" close-label="Dismiss" less-label="Show less"
          :more-label="moreLabel" @open="args.onOpen?.($event)" @dismiss="dismiss" />
        <p data-testid="below">The beds</p>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap on the top card opens it, and never spreads the stack. */
export const Stacked: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: /^The pump stopped/ }))
    await expect(args.onOpen).toHaveBeenCalledWith('pump')
    await expect(canvas.getByRole('button', { name: '+2 more' })).toHaveAttribute('aria-expanded', 'false')
  },
}

/** "+2 more" spreads the stack in place; a tap on a card there opens it; Show less gathers it again. */
export const Spread: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: '+2 more' }))
    await userEvent.click(canvas.getByRole('button', { name: /^Seeds run low/ }))
    await expect(args.onOpen).toHaveBeenCalledWith('seeds')
    await userEvent.click(canvas.getByRole('button', { name: 'Show less' }))
    await expect(canvas.getByRole('button', { name: '+2 more' })).toBeVisible()
  },
}

/** The stack spread. */
export const SpreadOpen: Story = { args: { isSpread: true } }

/** A lone item: the card, and no "+N more". */
export const One: Story = { args: { count: 1 } }

/**
 * Dismissing the top one of three: it slides away with its words still on it, the next takes its place showing its
 * own, and what is below does not move.
 */
export const DismissOneOfThree: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const below = canvas.getByTestId('below')
    const before = below.getBoundingClientRect().top
    await userEvent.click(canvas.getByRole('button', { name: 'Dismiss: The pump stopped' }))
    await expect(canvas.getByText('The pump stopped')).toBeVisible()
    await expect(canvas.getByText('Seeds run low')).toBeVisible()
    await waitFor(() => expect(canvas.queryByText('The pump stopped')).toBeNull())
    await expect(canvas.getByRole('button', { name: /^Seeds run low/ })).toBeVisible()
    await waitFor(() => expect(below.getBoundingClientRect().top).toBe(before))
  },
}

/** Dismissing the last one folds the stack away. */
export const DismissTheLast: Story = {
  args: { count: 1 },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Dismiss: The pump stopped' }))
    await waitFor(() => expect(canvas.queryByText('The pump stopped')).toBeNull())
  },
}
