/** The answer of the agent above the floating bar: while it works, done, a long one, its action, Close and a swipe down. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { LONG, RUSSIAN } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import AnswerCard from './AnswerCard.vue'
import type { AnswerAction } from './AnswerCard.types'

interface Knobs {
  text: string
  step: string
  isRunning: boolean
  actions: readonly AnswerAction[]
  onOpen?: () => void
  onDismiss?: () => void
  onAct?: (id: string) => void
}

const ACTIONS: readonly AnswerAction[] = [
  { id: 'undo', text: 'Undo' },
  { id: 'ok', text: 'OK', isMain: true },
]

const meta: Meta<Knobs> = {
  title: 'Phone/Answer card',
  component: AnswerCard,
  args: {
    text: 'Peas, kale and spinach can go out in March.',
    step: '',
    isRunning: false,
    actions: [],
  },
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
          <AnswerCard v-if="isShown" title="Numen" :text="args.text" :step="args.step" :is-running="args.isRunning"
            :actions="args.actions" open-label="Open chat"
            @open="args.onOpen?.()" @dismiss="onDismiss" @act="args.onAct?.($event)" />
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

const MARKDOWN = [
  '**Peas, kale and spinach** can go out in March:',
  '',
  '- cover them for the first two weeks',
  '- water in the morning',
  '',
  '> The bed by the shed drains badly.',
  '',
  '### Later',
  '',
  LONG,
  '',
  LONG,
  '',
  LONG,
  '',
  LONG,
].join('\n')

/** A long reply in Markdown fills half of the screen, and its text scrolls from the start. */
export const FarTooLong: Story = {
  args: { text: MARKDOWN, actions: ACTIONS },
  play: async ({ canvasElement }) => {
    const card = within(canvasElement).getByRole('status')
    const text = card.querySelector('.answer-card__text')!
    await expect(text.scrollHeight).toBeGreaterThan(text.clientHeight)
    await expect(text.scrollTop).toBe(0)
    await waitFor(() => expect(within(card).getByRole('button', { name: 'Undo' })).toBeVisible())
  },
}

/** A short reply with its actions under the card. */
export const WithAnAction: Story = { args: { text: 'Added a row to Seeds', actions: ACTIONS } }

/** A long reply has its actions under the card too. */
export const ALongOneWithAnAction: Story = {
  args: { text: `${LONG} ${LONG}`, actions: ACTIONS },
}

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

/** The button in the head opens the chat. */
export const Opens: Story = {
  args: { text: 'Added a row to Seeds', onOpen: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Open chat' }))
    await expect(args.onOpen).toHaveBeenCalledTimes(1)
  },
}

/** A card with an action acts on a tap of the action, without opening the chat. */
export const ActsWithoutOpening: Story = {
  args: { text: 'Added a row to Seeds', actions: ACTIONS, onOpen: fn(), onAct: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Undo' }))
    await expect(args.onAct).toHaveBeenCalledExactlyOnceWith('undo')
    await expect(args.onOpen).not.toHaveBeenCalled()
  },
}

/** A swipe down on the head puts the card away without opening it. */
export const GoesAwayOnASwipeDown: Story = {
  args: { onOpen: fn(), onDismiss: fn() },
  play: async ({ canvasElement, args }) => {
    const card = within(canvasElement).getByRole('status')
    const head = within(card).getByText('Numen')
    await userEvent.pointer([
      { keys: '[MouseLeft>]', target: head, coords: { clientX: 100, clientY: 100 } },
      { target: head, coords: { clientX: 100, clientY: 160 } },
      { keys: '[/MouseLeft]', target: head, coords: { clientX: 100, clientY: 160 } },
    ])
    await expect(args.onDismiss).toHaveBeenCalledTimes(1)
    await expect(args.onOpen).not.toHaveBeenCalled()
    await waitFor(() => expect(within(canvasElement).queryByRole('status')).toBeNull())
  },
}

/** An unfinished mark at the end of the arriving text is drawn as finished: the word is bold and no star is shown. */
export const ArrivingMarks: Story = {
  args: { text: '- **Load test**: no date\n- **Support', step: 'note read Beds', isRunning: true },
  play: async ({ canvasElement }) => {
    const card = within(canvasElement).getByRole('status')
    await expect(within(card).getByText('Support').closest('strong')).not.toBeNull()
    await expect(card).not.toHaveTextContent('*')
  },
}

/** The buttons slide away behind the card once it has no actions. */
export const ActionsGoAway: Story = {
  render: () => ({
    components: { AnswerCard },
    setup: () => ({ actions: ref(ACTIONS) }),
    template: `
      <div style="padding: 1.5rem">
        <AnswerCard title="Numen" text="Added a row to Seeds" open-label="Open chat" :actions="actions" @act="actions = []" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const card = within(within(canvasElement).getByRole('status'))
    await userEvent.click(card.getByRole('button', { name: 'Undo' }))
    await waitFor(() => expect(card.queryByRole('button', { name: 'Undo' })).toBeNull())
    await expect(card.getByText('Seeds')).toBeVisible()
  },
}
