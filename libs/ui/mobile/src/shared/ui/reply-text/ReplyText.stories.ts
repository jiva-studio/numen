/** What the agent answered: plain text, an action with Open and Undo, an undone action, and a list under the text. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG, RUSSIAN } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import ReplyText from './ReplyText.vue'

interface Knobs {
  text: string
  action: string
  isUndone: boolean
  onOpen?: () => void
  onUndo?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Reply text',
  component: ReplyText,
  argTypes: { isUndone: { control: 'boolean' } },
  args: {
    text: 'Peas, kale and spinach can go out in March. Start the tomato seedlings indoors.',
    action: '',
    isUndone: false,
  },
  render: (args) => ({
    components: { ReplyText },
    setup: () => {
      const isUndone = ref(args.isUndone)
      const onUndo = () => {
        isUndone.value = true
        args.onUndo?.()
      }
      return { args, isUndone, onUndo }
    },
    template: `
      <div style="padding: 1.5rem">
        <ReplyText :text="args.text" :action="args.action" :is-undone="isUndone"
          open-label="Open" undo-label="Undo" undone-label="undone"
          @open="args.onOpen?.()" @undo="onUndo" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A plain answer. */
export const AReplyText: Story = {}

/** An answer that did something, with Open and Undo. */
export const WithAnAction: Story = {
  args: { text: '', action: 'Added “Buy tomato seeds” to Seeds 2027' },
}

/** The same answer once undone. */
export const Undone: Story = {
  args: { text: '', action: 'Added “Buy tomato seeds” to Seeds 2027', isUndone: true },
}

/** An action and a text together. */
export const ActionAndText: Story = { args: { action: 'Moved Compost to Beds' } }

/** A text far too long. */
export const FarTooLong: Story = { args: { text: `${LONG} ${LONG}` } }

/** Cyrillic. */
export const OtherScripts: Story = { args: { text: RUSSIAN } }

/** A list of rows under the text. */
export const WithAList: Story = {
  render: () => ({
    components: { ReplyText },
    template: `
      <div style="padding: 1.5rem">
        <ReplyText text="Your notes fall into three topics." open-label="Open" undo-label="Undo" undone-label="undone">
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
    await expect(within(canvasElement).getByRole('button', { name: 'Undo' })).toBeVisible()
  },
}

/** Open hands on the press; Undo strikes the line through and takes the buttons away. */
export const OpensAndUndoes: Story = {
  args: { text: '', action: 'Added a row to Seeds', onOpen: fn(), onUndo: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Open' }))
    await expect(args.onOpen).toHaveBeenCalledTimes(1)
    await userEvent.click(canvas.getByRole('button', { name: 'Undo' }))
    await expect(args.onUndo).toHaveBeenCalledTimes(1)
    await expect(canvas.getByText('Added a row to Seeds — undone')).toBeVisible()
    await expect(canvas.queryByRole('button')).toBeNull()
  },
}
