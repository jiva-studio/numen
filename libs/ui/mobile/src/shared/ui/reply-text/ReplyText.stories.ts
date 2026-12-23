/** What the agent answered: plain text, an action with Open, a list under the text, and its Undo. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG, RUSSIAN } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import type { AnswerAction } from '../answer-card'
import ReplyText from './ReplyText.vue'

interface Knobs {
  text: string
  action: string
  note: string
  actions: readonly AnswerAction[]
  onOpen?: () => void
  onAct?: (id: string) => void
}

const UNDO: readonly AnswerAction[] = [{ id: 'undo', text: 'Undo' }]

const meta: Meta<Knobs> = {
  title: 'Phone/Reply text',
  component: ReplyText,
  args: {
    text: 'Peas, kale and spinach can go out in March. Start the tomato seedlings indoors.',
    action: '',
    note: '',
    actions: [],
  },
  render: (args) => ({
    components: { ReplyText },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1.5rem">
        <ReplyText :text="args.text" :action="args.action" open-label="Open" :note="args.note"
          :actions="args.actions" @open="args.onOpen?.()" @act="args.onAct?.($event)" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A plain answer. */
export const AReplyText: Story = {}

/** An answer that did something, with Open. */
export const WithAnAction: Story = {
  args: { text: '', action: 'Added “Buy tomato seeds” to Seeds 2027' },
}

/** An action and a text together. */
export const ActionAndText: Story = { args: { action: 'Moved Compost to Beds' } }

export const FarTooLong: Story = { args: { text: `${LONG} ${LONG}` } }

/** Cyrillic. */
export const OtherScripts: Story = { args: { text: RUSSIAN } }

/** A list of rows under the text. */
export const WithAList: Story = {
  render: () => ({
    components: { ReplyText },
    template: `
      <div style="padding: 1.5rem">
        <ReplyText text="Your notes fall into three topics." open-label="Open">
          <ul style="margin: 0; padding-inline-start: 1.25rem"><li>Beds</li><li>Plans</li><li>Kitchen</li></ul>
        </ReplyText>
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getAllByRole('listitem')).toHaveLength(3)
  },
}

/** An action in the dark. */
export const Dark: Story = {
  globals: DARK,
  args: { action: 'Added a row to Seeds' },
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByRole('button', { name: 'Open' })).toBeVisible()
  },
}

/** Open hands on the press. */
export const Opens: Story = {
  args: { text: '', action: 'Added a row to Seeds', onOpen: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Open' }))
    await expect(args.onOpen).toHaveBeenCalledTimes(1)
  },
}

/** An answer whose change can be undone has Undo under it. */
export const WithUndo: Story = {
  args: { action: 'Moved Compost to Beds', actions: UNDO, onAct: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Undo' }))
    await expect(args.onAct).toHaveBeenCalledWith('undo')
  },
}

/** After its undo the answer stays and says what was undone. */
export const Undone: Story = {
  args: { action: 'Moved Compost to Beds', note: 'Undone: Compost' },
}

/** An undo that failed says why, and Undo is offered again. */
export const UndoFailed: Story = {
  args: {
    action: 'Moved Compost to Beds',
    note: 'The changes could not be undone',
    actions: UNDO,
  },
}
