/** A failure that leaves the phone nothing to show: Numen that could not start again, on the whole screen. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { Unplug } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import ErrorScreen from './ErrorScreen.vue'

interface Knobs {
  title: string
  text: string
  actionLabel: string
  isBusy: boolean
  onAct?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Feedback/Error screen',
  component: ErrorScreen,
  args: {
    title: 'Numen could not start',
    text: 'Try again, or close the app and open it again.',
    actionLabel: 'Try again',
    isBusy: false,
  },
  render: (args) => ({
    components: { ErrorScreen, Unplug },
    setup: () => ({ args }),
    template: `
      <div style="block-size: 52rem; max-inline-size: 24.375rem; background: var(--numen-surface)">
        <ErrorScreen
          :title="args.title"
          :text="args.text"
          :action-label="args.actionLabel"
          :is-busy="args.isBusy"
          @act="args.onAct?.()"
        >
          <template #icon><Unplug /></template>
        </ErrorScreen>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Numen did not start again after the phone unloaded it: the sticker, the title, the reason and Try again. */
export const CouldNotStart: Story = {}

/** The try runs: Try again is off. */
export const Trying: Story = {
  args: { isBusy: true, onAct: fn() },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByRole('button', { name: 'Try again' })).toBeDisabled()
  },
}

/** A title in Cyrillic with a word that has nothing to break at wraps, and so does a reason far too long. */
export const AwkwardText: Story = {
  args: { title: `${RUSSIAN} ${UNBREAKABLE}`, text: `${LONG} ${LONG}` },
}

/** Try again is passed on. */
export const TriesAgain: Story = {
  tags: ['behavior'],
  args: { onAct: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Try again' }))
    await expect(args.onAct).toHaveBeenCalledTimes(1)
  },
}
