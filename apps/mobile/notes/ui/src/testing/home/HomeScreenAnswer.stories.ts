/**
 * The answer of the agent above the bar of the home screen: a short and a long one, one whose change can be undone, a
 * next message written under it, and the way from it to its chat.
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
  },
}

/**
 * A long answer arrives in the card: its Markdown is drawn, the card grows up to half of the screen, and the text
 * stays at its start until the person scrolls it.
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
