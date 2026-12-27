/** What does not work, at the head of a sheet: an alarm with a quieter line, a caution alone, and one that opens. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import SheetStatus from './SheetStatus.vue'

interface Knobs {
  title: string
  detail: string
  tone: 'alarm' | 'caution'
  isTappable: boolean
  onOpen?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Sheets/Sheet status',
  component: SheetStatus,
  args: {
    title: 'Could not sign in',
    detail: 'Could not sync the vault «Orchard»',
    tone: 'alarm',
    isTappable: false,
  },
  render: (args) => ({
    components: { SheetStatus },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1rem; max-inline-size: 22rem">
        <SheetStatus :title="args.title" :detail="args.detail" :tone="args.tone"
          :is-tappable="args.isTappable" @open="args.onOpen?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Sync stopped until the person acts: the title, and what else does not work under it. */
export const AnAlarm: Story = {
  play: async ({ canvasElement }) => {
    const status = within(canvasElement).getByRole('status')
    await expect(status).toHaveTextContent('Could not sign in')
    await expect(status).toHaveTextContent('Could not sync the vault «Orchard»')
  },
}

/** A problem that passes by itself, with no quieter line. */
export const ACaution: Story = {
  args: { title: 'The sync server is busy', detail: '', tone: 'caution' },
}

/** A row that opens where the person solves the problem: a button with a chevron. */
export const Opens: Story = {
  args: { tone: 'caution', isTappable: true, onOpen: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: /Could not sign in/ }))
    await expect(args.onOpen).toHaveBeenCalledTimes(1)
  },
}
