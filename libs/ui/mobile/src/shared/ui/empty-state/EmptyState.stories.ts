/** What a phone screen says when it is empty: an empty vault with its action, and a search that found nothing. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Inbox } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import EmptyState from './EmptyState.vue'

interface Knobs {
  title: string
  hint: string
  actionLabel: string
  hasIcon: boolean
  onAct?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Empty state',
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

/** A hint far too long wraps under the title. */
export const FarTooLong: Story = { args: { hint: `${LONG} ${LONG}` } }

/** Cyrillic. */
export const OtherScripts: Story = { args: { title: RUSSIAN } }

/** A title with nothing to break at. */
export const NothingToBreakAt: Story = { args: { title: UNBREAKABLE } }

export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByText('No notes in this vault')).toBeVisible()
  },
}

/** The action is passed on. */
export const Acts: Story = {
  args: { onAct: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Create note' }))
    await expect(args.onAct).toHaveBeenCalledTimes(1)
  },
}
