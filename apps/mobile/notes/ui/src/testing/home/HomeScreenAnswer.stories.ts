/**
 * The answer of the agent above the bar of the home screen: a short and a long one, one whose change can be undone, a
 * next message written under it, the next answer in its place, the way from it to its chat, and Undo in the chat.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getButton, openView, sendMessage } from '@/testing/home'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = { title: 'Phone/Home screen/Answer', ...PHONE_STORY }

export default meta
type Story = StoryObj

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
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Ask Numen; hold to talk'))
    await userEvent.type(
      canvas.getByRole('textbox', { name: 'Message to Numen' }),
      'What is still open before the beta?',
    )
    await userEvent.click(getButton(canvasElement, 'Send to Numen; hold to talk'))
    await expect(
      await canvas.findByRole('heading', { name: 'What to do first' }, { timeout: 15_000 }),
    ).toBeInTheDocument()
    await expect(canvas.queryByRole('button', { name: 'Undo' })).toBeNull()
    await expect(canvas.queryByRole('button', { name: 'OK' })).toBeNull()
  },
}

/** A long answer that changed a note offers Undo and OK under the card once it is complete. */
export const ALongAnswerCardWithUndo: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Ask Numen; hold to talk'))
    await userEvent.type(
      canvas.getByRole('textbox', { name: 'Message to Numen' }),
      'Add a plan for the beta to Launch checklist',
    )
    await userEvent.click(getButton(canvasElement, 'Send to Numen; hold to talk'))
    await expect(
      await canvas.findByRole('button', { name: 'Undo' }, { timeout: 15_000 }),
    ).toBeVisible()
  },
}

/** The card stays while the person writes the next message, and rises as the message takes more lines. */
export const ALongMessageUnderAnAnswer: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const card = await sendMessage(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Ask Numen; hold to talk'))
    const field = canvas.getByRole('textbox', { name: 'Message to Numen' })
    await userEvent.type(
      field,
      'Move the review to Friday, tell me who else has to see the mockups, and add the open questions from the last weekly',
    )
    await expect(within(card).getByRole('button', { name: 'Undo' })).toBeVisible()
  },
}

/** A message sent from the views is answered in a card above the bar, and the card opens the chat. */
export const AnAnswer: Story = {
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

/** The next answer takes the place of the one before it, whose Undo and OK slide away behind the card. */
export const TheNextAnswer: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const card = await sendMessage(canvasElement)
    await waitFor(() => expect(within(card).getByRole('button', { name: 'Undo' })).toBeVisible())
    await userEvent.click(getButton(canvasElement, 'Ask Numen; hold to talk'))
    await userEvent.type(
      canvas.getByRole('textbox', { name: 'Message to Numen' }),
      'What is still open before the beta?',
    )
    await userEvent.click(getButton(canvasElement, 'Send to Numen; hold to talk'))
    await waitFor(() => expect(within(card).queryByRole('button', { name: 'Undo' })).toBeNull())
    await expect(within(card).queryByRole('button', { name: 'OK' })).toBeNull()
    await expect(
      await within(card).findByRole('link', { name: 'Launch checklist' }),
    ).toBeInTheDocument()
    await expect(card).not.toHaveTextContent('Review Anna’s badge mockups')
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
    await expect(buttons).toHaveLength(2)
    buttons[0]!.scrollIntoView({ block: 'center' })
  },
}

/** An earlier change is undone in the chat: the reply stays and says what was undone, and the later one keeps Undo. */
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
    await expect(page.getAllByRole('button', { name: 'Undo' })).toHaveLength(1)
  },
}
