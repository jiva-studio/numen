/** The answer of the agent above the floating bar: while it works, done, a long one, Close and a swipe down. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { LONG, RUSSIAN } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import AnswerCard from './AnswerCard.vue'

interface Knobs {
  text: string
  step: string
  isRunning: boolean
  onOpen?: () => void
  onDismiss?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Answer card',
  component: AnswerCard,
  args: { text: 'Peas, kale and spinach can go out in March.', step: '', isRunning: false },
  render: (args) => ({
    components: { AnswerCard },
    setup: () => {
      const isShown = ref(true)
      const onDismiss = () => {
        isShown.value = false
        args.onDismiss?.()
      }
      return { args, isShown, onDismiss }
    },
    template: `
      <div style="position: relative; block-size: 100vh; background: var(--numen-surface)">
        <div style="position: absolute; inset-inline: 0.75rem; inset-block-end: var(--numen-float-above)">
          <AnswerCard v-if="isShown" :text="args.text" :step="args.step" :is-running="args.isRunning"
            open-label="Open the chat" close-label="Close" @open="args.onOpen?.()" @dismiss="onDismiss" />
        </div>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A reply. */
export const AnAnswerCard: Story = {}

/** The agent works: the step it runs now, and no text yet. */
export const Working: Story = {
  args: { text: '', step: 'note write Plans/Seeds 2027.md', isRunning: true },
  play: async ({ canvasElement }) => {
    const card = within(canvasElement).getByRole('status')
    await expect(card).toHaveAttribute('aria-busy', 'true')
    await expect(card).toHaveTextContent('note write Plans/Seeds 2027.md')
  },
}

/** The reply streams in under the step. */
export const Streaming: Story = {
  args: {
    text: 'Added “Buy tomato seeds” to',
    step: 'note read Plans/Seeds 2027.md',
    isRunning: true,
  },
}

/** A reply far too long keeps its end in view. */
export const FarTooLong: Story = { args: { text: `${LONG} ${LONG} ${LONG}` } }

/** Cyrillic. */
export const OtherScripts: Story = { args: { text: RUSSIAN } }

export const Dark: Story = {
  globals: DARK,
  args: { text: 'Peas go out', step: 'search Beds', isRunning: true },
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    const card = within(canvasElement).getByRole('status')
    await waitFor(() => expect(card).toBeVisible())
  },
}

/** A tap on the card opens the chat. */
export const Opens: Story = {
  args: { text: 'Added a row to Seeds', onOpen: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(
      within(canvasElement).getByRole('button', { name: 'Open the chat: Added a row to Seeds' }),
    )
    await expect(args.onOpen).toHaveBeenCalledTimes(1)
  },
}

/** Close puts the card away without opening it. */
export const GoesAwayOnClose: Story = {
  args: { isRunning: true, step: 'search Beds', onOpen: fn(), onDismiss: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Close' }))
    await expect(args.onDismiss).toHaveBeenCalledTimes(1)
    await expect(args.onOpen).not.toHaveBeenCalled()
    await waitFor(() => expect(within(canvasElement).queryByRole('status')).toBeNull())
  },
}

/** A swipe down puts the card away without opening it. */
export const GoesAwayOnASwipeDown: Story = {
  args: { onOpen: fn(), onDismiss: fn() },
  play: async ({ canvasElement, args }) => {
    const card = within(canvasElement).getByRole('status')
    const text = within(card).getAllByRole('button')[0]!
    await userEvent.pointer([
      { keys: '[MouseLeft>]', target: text, coords: { clientX: 100, clientY: 100 } },
      { target: text, coords: { clientX: 100, clientY: 160 } },
      { keys: '[/MouseLeft]', target: text, coords: { clientX: 100, clientY: 160 } },
    ])
    await expect(args.onDismiss).toHaveBeenCalledTimes(1)
    await expect(args.onOpen).not.toHaveBeenCalled()
    await waitFor(() => expect(within(canvasElement).queryByRole('status')).toBeNull())
  },
}
