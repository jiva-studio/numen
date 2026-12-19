/** A reminder the person can close: its title, its text, its action and Close. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { ARABIC, LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import ReminderCard from './ReminderCard.vue'

interface Knobs {
  title: string
  text: string
  actionLabel: string
  onAct?: () => void
  onClose?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Reminder card',
  component: ReminderCard,
  args: {
    title: 'Back up your identity',
    text: 'Your identity is kept only on this phone. Check the recovery words to bring it back if this phone is lost.',
    actionLabel: 'Back up',
  },
  render: (args) => ({
    components: { ReminderCard },
    setup: () => {
      const isShown = ref(true)
      const onClose = () => {
        isShown.value = false
        args.onClose?.()
      }
      return { args, isShown, onClose }
    },
    template: `
      <div style="padding: 0.75rem; max-inline-size: 26rem; background: var(--numen-surface)">
        <ReminderCard v-if="isShown" :title="args.title" :text="args.text" :action-label="args.actionLabel"
          close-label="Close" @act="args.onAct?.()" @close="onClose" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** The reminder of an identity without backup. */
export const AReminderCard: Story = {}

/** A text far too long wraps under the title. */
export const FarTooLong: Story = { args: { text: `${LONG} ${LONG}` } }

/** Cyrillic. */
export const OtherScripts: Story = { args: { title: RUSSIAN, text: ARABIC } }

/** A title with nothing to break at. */
export const NothingToBreakAt: Story = { args: { title: UNBREAKABLE } }

/** No text under the title. */
export const NoText: Story = { args: { text: '' } }

export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    const card = within(canvasElement).getByRole('region')
    await waitFor(() => expect(card).toBeVisible())
  },
}

/** The action is passed on, and the card stays. */
export const Acts: Story = {
  args: { onAct: fn(), onClose: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Back up' }))
    await expect(args.onAct).toHaveBeenCalledTimes(1)
    await expect(args.onClose).not.toHaveBeenCalled()
  },
}

/** Close puts the card away without the action. */
export const GoesAwayOnClose: Story = {
  args: { onAct: fn(), onClose: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Close' }))
    await expect(args.onClose).toHaveBeenCalledTimes(1)
    await expect(args.onAct).not.toHaveBeenCalled()
    await waitFor(() => expect(within(canvasElement).queryByRole('region')).toBeNull())
  },
}
