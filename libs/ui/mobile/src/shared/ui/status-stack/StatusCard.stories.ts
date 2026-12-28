/** One thing that does not work as a card: a tap opens it, its close control dismisses it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import StatusCard from './StatusCard.vue'
import type { StackedStatus } from './StatusStack.types'

const PUMP: StackedStatus = {
  id: 'pump',
  title: 'The pump stopped',
  detail: 'The beds are not watered',
  tone: 'alarm',
}

interface Knobs {
  tone: StackedStatus['tone']
  isStatic: boolean
  onOpen?: () => void
  onDismiss?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Feedback/Status card',
  component: StatusCard,
  argTypes: { tone: { control: 'inline-radio', options: ['alarm', 'caution', 'info'] } },
  args: { tone: 'alarm', isStatic: false, onOpen: fn(), onDismiss: fn() },
  render: (args) => ({
    components: { StatusCard },
    setup: () => ({ args, item: { ...PUMP, tone: args.tone } }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <StatusCard :item="item" :detail="item.detail" close-label="Dismiss" :is-static="args.isStatic"
          @open="args.onOpen?.()" @dismiss="args.onDismiss?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap on the card opens it; the close control dismisses it and opens nothing. */
export const OpensAndDismisses: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: /^The pump stopped/ }))
    await expect(args.onOpen).toHaveBeenCalledOnce()
    await userEvent.click(canvas.getByRole('button', { name: 'Dismiss: The pump stopped' }))
    await expect(args.onDismiss).toHaveBeenCalledOnce()
    await expect(args.onOpen).toHaveBeenCalledOnce()
  },
}

/** On the page it would open the card is no button; only the close control acts. */
export const OnItsPage: Story = {
  args: { isStatic: true, tone: 'caution' },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getAllByRole('button')).toHaveLength(1)
  },
}

/** An event that stops nothing, marked by an icon. */
export const Info: Story = { args: { tone: 'info' } }
