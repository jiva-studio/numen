/** What a phone screen says when it is empty: an empty vault with its action, and a search that found nothing. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Inbox } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import EmptyState from './EmptyState.vue'

interface Knobs {
  title: string
  hint: string
  actionLabel: string
  hasIcon: boolean
  onAct?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Feedback/Empty state',
  component: EmptyState,
  args: {
    title: 'No notes in this vault',
    hint: 'Create a note to see it here.',
    actionLabel: 'Create note',
    hasIcon: true,
  },
  render: (args) => ({
    components: { EmptyState, Inbox },
    setup: () => ({ args }),
    template: `
      <div style="block-size: 32rem; max-inline-size: 26rem; background: var(--numen-surface)">
        <EmptyState :title="args.title" :hint="args.hint" :action-label="args.actionLabel" @act="args.onAct?.()">
          <template v-if="args.hasIcon" #icon><Inbox /></template>
        </EmptyState>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A vault with no notes: the icon, the title, the hint and Create note. */
export const AnEmptyVault: Story = {}

/** A search that found nothing: one quiet line. */
export const NoMatches: Story = {
  args: { title: 'No matches', hint: '', actionLabel: '', hasIcon: false },
}

/** A title in Cyrillic with a word that has nothing to break at wraps, and so does a hint far too long. */
export const AwkwardText: Story = {
  args: { title: `${RUSSIAN} ${UNBREAKABLE}`, hint: `${LONG} ${LONG}` },
}

/** The action is passed on. */
export const Acts: Story = {
  tags: ['behavior'],
  args: { onAct: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Create note' }))
    await expect(args.onAct).toHaveBeenCalledTimes(1)
  },
}
