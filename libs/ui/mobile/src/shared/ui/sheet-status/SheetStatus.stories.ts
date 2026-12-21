/** What does not work, at the head of a sheet: an alarm with a quieter line, and a caution alone. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import SheetStatus from './SheetStatus.vue'

interface Knobs {
  title: string
  detail: string
  tone: 'alarm' | 'caution'
}

const meta: Meta<Knobs> = {
  title: 'Phone/Sheet status',
  component: SheetStatus,
  args: {
    title: 'Could not sign in',
    detail: 'Could not sync the vault «Orchard»',
    tone: 'alarm',
  },
  render: (args) => ({
    components: { SheetStatus },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1rem; max-inline-size: 22rem">
        <SheetStatus :title="args.title" :detail="args.detail" :tone="args.tone" />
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
