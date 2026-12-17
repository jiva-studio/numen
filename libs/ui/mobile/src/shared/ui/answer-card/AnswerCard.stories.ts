/** An answer that arrived above the floating bar: a reply, an action with Undo, a long one, and a swipe down. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { LONG, RUSSIAN } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import AnswerCard from './AnswerCard.vue'

interface Knobs {
  text: string
  actionLabel: string
  onOpen?: () => void
  onAct?: () => void
  onDismiss?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Answer card',
  component: AnswerCard,
  args: { text: 'Peas, kale and spinach can go out in March.', actionLabel: '' },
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
          <AnswerCard v-if="isShown" :text="args.text" :action-label="args.actionLabel" open-label="Open the chat"
            @open="args.onOpen?.()" @act="args.onAct?.()" @dismiss="onDismiss" />
        </div>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A reply. */
export const AnAnswerCard: Story = {}

/** An action, which can be undone from the card. */
export const WithUndo: Story = {
  args: { text: 'Added “Buy tomato seeds” to Seeds 2027', actionLabel: 'Undo' },
}

/** A reply far too long is cut to two lines. */
export const FarTooLong: Story = { args: { text: `${LONG} ${LONG}` } }

/** Cyrillic. */
export const OtherScripts: Story = { args: { text: RUSSIAN } }

/** The card in the dark. */
export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    const card = within(canvasElement).getByRole('status')
    await waitFor(() => expect(card).toBeVisible())
  },
}

/** A tap on the text opens the chat; Undo acts. */
export const OpensAndActs: Story = {
  args: { text: 'Added a row to Seeds', actionLabel: 'Undo', onOpen: fn(), onAct: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(
      canvas.getByRole('button', { name: 'Open the chat: Added a row to Seeds' }),
    )
    await expect(args.onOpen).toHaveBeenCalledTimes(1)
    await userEvent.click(canvas.getByRole('button', { name: 'Undo' }))
    await expect(args.onAct).toHaveBeenCalledTimes(1)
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
