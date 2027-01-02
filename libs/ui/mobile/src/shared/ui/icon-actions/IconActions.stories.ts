/** The quiet icons under a text: two actions and one that is marked. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Copy, ThumbsDown, ThumbsUp } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import type { IconAction } from './IconActions.types'
import IconActions from './IconActions.vue'

const ACTIONS: readonly IconAction[] = [
  { id: 'copy', text: 'Copy', icon: Copy },
  { id: 'up', text: 'Good advice', icon: ThumbsUp, isMarked: true },
  { id: 'down', text: 'Bad advice', icon: ThumbsDown, isMarked: false },
]

interface Knobs {
  onAct?: (id: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Messages/Icon actions',
  component: IconActions,
  args: { onAct: fn() },
  render: (args) => ({
    components: { IconActions },
    setup: () => ({ args, actions: ACTIONS }),
    template: `
      <div style="padding: 1.5rem">
        <p style="margin: 0">Peas can go out in March.</p>
        <IconActions :actions="actions" @act="args.onAct?.($event)" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap passes the action on; the marked one says so to a screen reader. */
export const Acts: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByRole('button', { name: 'Good advice', pressed: true })).toBeVisible()
    await userEvent.click(canvas.getByRole('button', { name: 'Bad advice' }))
    await expect(args.onAct).toHaveBeenCalledWith('down')
  },
}
