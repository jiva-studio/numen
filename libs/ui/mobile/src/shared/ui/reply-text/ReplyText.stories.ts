/** What the agent answered: plain text, a list under the text, and what the answer changed with its Undo. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG, RUSSIAN } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import type { AnswerAction } from '../answer-card'
import ReplyText from './ReplyText.vue'
import type { ReplyChange } from './ReplyText.types'

interface Knobs {
  text: string
  note: string
  changes: readonly ReplyChange[]
  actions: readonly AnswerAction[]
  onOpen?: (id: string) => void
  onAct?: (id: string) => void
}

const UNDO: readonly AnswerAction[] = [{ id: 'undo', text: 'Undo' }]

const createChange = (text: string, isDeleted = false): ReplyChange => ({
  id: `Garden/${text}.md`,
  text,
  isDeleted,
})

const COMPOST = [createChange('Compost')]

const MANY = [
  createChange('Old seed list', true),
  ...['Seeds 2027', 'Beds', 'Compost', 'Watering plan for the south beds and the greenhouse'].map(
    (text) => createChange(text),
  ),
  ...['Tomatoes', 'Kale', 'Tools'].map((text) => createChange(text)),
]

const meta: Meta<Knobs> = {
  title: 'Phone/Reply text',
  component: ReplyText,
  args: {
    text: 'Peas, kale and spinach can go out in March. Start the tomato seedlings indoors.',
    note: '',
    changes: [],
    actions: [],
  },
  render: (args) => ({
    components: { ReplyText },
    setup: () => ({
      args,
      words: { deleted: 'Deleted', getMore: (count: number) => `${count} more` },
    }),
    template: `
      <div style="padding: 1.5rem">
        <ReplyText :text="args.text" :changes="args.changes" :change-words="words" :note="args.note"
          :actions="args.actions" @open="args.onOpen?.($event)" @act="args.onAct?.($event)" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A plain answer. */
export const AReplyText: Story = {}

/** An answer that changed one note: its name opens it, and Undo is after it. */
export const WithAChange: Story = {
  args: { changes: COMPOST, actions: UNDO, onOpen: fn(), onAct: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Compost' }))
    await expect(args.onOpen).toHaveBeenCalledWith('Garden/Compost.md')
    await userEvent.click(canvas.getByRole('button', { name: 'Undo' }))
    await expect(args.onAct).toHaveBeenCalledWith('undo')
  },
}

/** Of many changes the first five show, a deleted note with its mark. */
export const WithManyChanges: Story = { args: { changes: MANY, actions: UNDO } }

/** A tap on the count shows the rest of the changes. */
export const WithEveryChange: Story = {
  args: { changes: MANY, actions: UNDO },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: '3 more' }))
    await expect(canvas.getByRole('button', { name: 'Tools' })).toBeVisible()
  },
}

export const FarTooLong: Story = { args: { text: `${LONG} ${LONG}` } }

/** Cyrillic. */
export const OtherScripts: Story = { args: { text: RUSSIAN } }

/** A list of rows under the text. */
export const WithAList: Story = {
  render: () => ({
    components: { ReplyText },
    setup: () => ({
      words: { deleted: 'Deleted', getMore: (count: number) => `${count} more` },
    }),
    template: `
      <div style="padding: 1.5rem">
        <ReplyText text="Your notes fall into three topics." :change-words="words">
          <ul style="margin: 0; padding-inline-start: 1.25rem"><li>Beds</li><li>Plans</li><li>Kitchen</li></ul>
        </ReplyText>
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getAllByRole('listitem')).toHaveLength(3)
  },
}

/** Many changes in the dark. */
export const Dark: Story = {
  globals: DARK,
  args: { changes: MANY, actions: UNDO },
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByRole('button', { name: 'Beds' })).toBeVisible()
  },
}

/** After its undo the answer stays and says what was undone. */
export const Undone: Story = { args: { note: 'Undone: Compost' } }

/** An undo that failed says why, and Undo is offered again. */
export const UndoFailed: Story = {
  args: { changes: COMPOST, note: 'The changes could not be undone', actions: UNDO },
}
