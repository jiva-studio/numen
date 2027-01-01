/**
 * The answer of the agent above the bar of the home screen: a short and a long one, one whose change can be undone, a
 * next message written under it, the conversation continuing in it, the way to its chat, and Undo in the chat.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getPointerPosition, isBefore } from '@numen/ui/testing'
import { getButton, openNote, openView, sendMessage } from '@/testing/home'
import { lowerKeyboard, raiseKeyboard } from '@/testing/home/fixtures/keyboard'
import { createStoryTimer } from '@/testing/home/fixtures/storyTimer'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = { title: 'Screens/Phone/Chats/Answer', ...PHONE_STORY }

export default meta
type Story = StoryObj

const words = createStoryTimer()

const askForPlan = async (canvasElement: HTMLElement, message: string) => {
  const canvas = within(canvasElement)
  await userEvent.click(getButton(canvasElement, 'Ask Numen'))
  await userEvent.type(canvas.getByRole('textbox', { name: 'Message to Numen' }), message)
  await userEvent.click(getButton(canvasElement, 'Send to Numen'))
  return waitFor(() => {
    const found = canvas
      .getAllByRole('status')
      .find((one) => one.textContent.includes('note read Launch checklist'))
    if (!found) throw new Error('no answer yet')
    return found
  })
}

/** A message sent from the notes is answered in a card above the bar, with Undo for the change it made. */
export const AnAnswerCard: Story = {
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    const answer = await sendMessage(canvasElement)
    await waitFor(() => expect(within(answer).getByRole('button', { name: 'Undo' })).toBeVisible())
    await expect(within(answer).getByRole('button', { name: 'OK' })).toBeVisible()
  },
}

/**
 * A long answer arrives in the card: its Markdown is drawn, the card grows up to half of the screen, and the text
 * stays at its start until the person scrolls it. It changed no note, so the card has no buttons under it.
 */
export const ALongAnswerCard: Story = {
  parameters: { timer: words.timer },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const card = await askForPlan(canvasElement, 'What is still open before the beta?')
    await words.runNext()
    const firstHeight = card.clientHeight
    await words.runAll()
    await expect(
      await within(card).findByRole('heading', { name: 'What to do first' }),
    ).toBeInTheDocument()
    await expect(card.clientHeight).toBeGreaterThan(firstHeight)
    await expect(canvas.queryByRole('button', { name: 'Undo' })).toBeNull()
    await expect(canvas.queryByRole('button', { name: 'OK' })).toBeNull()
  },
}

export const ExpandedAboveTheKeyboard: Story = {
  tags: ['behavior'],
  parameters: { timer: words.timer },
  beforeEach: () => lowerKeyboard,
  play: async ({ canvasElement }) => {
    const card = await askForPlan(canvasElement, 'What is still open before the beta?')
    await words.runAll()
    const handle = within(card).getByRole('button', { expanded: false })
    await userEvent.click(handle)
    const bar = canvasElement.querySelector('.floating-bar')
    if (!bar) throw new Error('Missing floating bar')
    raiseKeyboard(canvasElement, 'covers the page')
    const keyboard = within(canvasElement).getByTestId('keyboard')
    await waitFor(() =>
      expect(getPointerPosition(bar, 0, 1).clientY).toBeLessThanOrEqual(
        getPointerPosition(keyboard, 0, 0).clientY,
      ),
    )
    await expect(isBefore(card, bar, 'vertical')).toBe(true)
    await expect(getPointerPosition(card, 0, 0).clientY).toBeGreaterThanOrEqual(0)
    await expect(handle).toHaveAttribute('aria-expanded', 'true')
  },
}

/** A long answer that changed a note offers Undo and OK under the card once it is complete. */
export const ALongAnswerCardWithUndo: Story = {
  parameters: { timer: words.timer },
  play: async ({ canvasElement }) => {
    const card = await askForPlan(canvasElement, 'Add a plan for the beta to Launch checklist')
    await expect(within(card).queryByRole('button', { name: 'Undo' })).toBeNull()
    await words.runAll()
    await waitFor(() => expect(within(card).getByRole('button', { name: 'Undo' })).toBeVisible())
    await expect(within(card).getByRole('button', { name: 'OK' })).toBeVisible()
  },
}

/** The card stays while the person writes the next message, and rises as the message takes more lines. */
export const ALongMessageUnderAnAnswer: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const card = await sendMessage(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Ask Numen'))
    const field = canvas.getByRole('textbox', { name: 'Message to Numen' })
    await userEvent.type(
      field,
      'Move the review to Friday, tell me who else has to see the mockups, and add the open questions from the last weekly',
    )
    await expect(within(card).getByRole('button', { name: 'Undo' })).toBeVisible()
  },
}

/** The button in the card of an answer opens the chat the answer belongs to. */
export const OpensTheChatOfAnAnswer: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const answer = await sendMessage(canvasElement)
    await userEvent.click(within(answer).getByRole('button', { name: 'Open chat' }))
    const page = await canvas.findByRole('region', { name: 'Page' })
    await waitFor(() =>
      expect(within(page).getAllByText('Add review Anna’s badge mockups')).toHaveLength(2),
    )
  },
}

/** Back in the chat of an answer given over a note returns to the note, with Back and Edit in the bar. */
export const BackFromAChatToItsNote: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openNote(canvasElement)
    const answer = await sendMessage(canvasElement)
    await userEvent.click(within(answer).getByRole('button', { name: 'Open chat' }))
    await waitFor(() => expect(canvas.queryByRole('button', { name: 'Edit' })).toBeNull())
    await userEvent.click(getButton(canvasElement, 'Back'))

    for (const name of ['Back', 'Edit']) {
      await waitFor(() => expect(getButton(canvasElement, name)).toBeVisible())
      await expect(getButton(canvasElement, name).closest('[inert]')).toBeNull()
    }
  },
}

/** The next message and reply follow the first answer in the same card. Undo and OK belong to the latest reply. */
export const TheNextAnswer: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const card = await sendMessage(canvasElement)
    await waitFor(() => expect(within(card).getByRole('button', { name: 'Undo' })).toBeVisible())
    const handle = within(card).getByRole('button', { expanded: false })
    await userEvent.click(handle)
    await userEvent.click(getButton(canvasElement, 'Ask Numen'))
    await userEvent.type(
      canvas.getByRole('textbox', { name: 'Message to Numen' }),
      'What is still open before the beta?',
    )
    await userEvent.click(getButton(canvasElement, 'Send to Numen'))
    await waitFor(() => expect(within(card).queryByRole('button', { name: 'Undo' })).toBeNull())
    await expect(within(card).queryByRole('button', { name: 'OK' })).toBeNull()
    await expect(
      await within(card).findByRole('link', { name: 'Launch checklist' }),
    ).toBeInTheDocument()
    await expect(card).toHaveTextContent('Review Anna’s badge mockups')
    await expect(card).toHaveTextContent('What is still open before the beta?')
    const question = within(card).getByText('What is still open before the beta?')
    const replies = card.querySelectorAll('.prose-numen')
    await expect(replies).toHaveLength(2)
    for (const reply of replies) {
      await expect(getComputedStyle(reply).fontSize).toBe(getComputedStyle(question).fontSize)
    }
    await expect(handle).toBeVisible()
    await expect(handle).toHaveAttribute('aria-expanded', 'true')
  },
}

const openSyncChat = async (canvasElement: HTMLElement) => {
  const canvas = within(canvasElement)
  await openView(canvasElement, 'Chats')
  await userEvent.click(canvas.getByRole('button', { name: /What we decided about sync/ }))
  return within(await canvas.findByRole('region', { name: 'Page' }))
}

/** Undo is under each reply of a chat that changed a note, the earlier one too. */
export const AChatWithUndo: Story = {
  play: async ({ canvasElement }) => {
    const page = await openSyncChat(canvasElement)
    const buttons = await page.findAllByRole('button', { name: 'Undo' })
    await expect(buttons).toHaveLength(4)
    buttons[0]!.scrollIntoView({ block: 'center' })
  },
}

/** An earlier change is undone in the chat: the reply stays and says what was undone, and the later ones keep Undo. */
export const AnUndoneReplyInAChat: Story = {
  play: async ({ canvasElement }) => {
    const page = await openSyncChat(canvasElement)
    const [earlier] = await page.findAllByRole('button', { name: 'Undo' })
    await userEvent.click(earlier!)
    const note = await page.findByText('Undone: Offline sync design')
    note.scrollIntoView({ block: 'center' })
    await expect(within(canvasElement).getByRole('region', { name: 'Page' })).toHaveTextContent(
      'It is the last item under Open questions',
    )
    await expect(page.getAllByRole('button', { name: 'Undo' })).toHaveLength(3)
  },
}
