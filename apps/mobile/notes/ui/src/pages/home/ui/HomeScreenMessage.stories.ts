/**
 * A message to the agent on the home screen: a short one, a long one that takes the whole width, one put aside as a
 * draft, a long one in a chat, and the end of the chat above it.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getButton, openView } from '@/testing/home'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = { title: 'Screens/Phone/Chats/Message', ...PHONE_STORY }

export default meta
type Story = StoryObj

const LONG =
  'Move the review to Friday, tell me who else has to see the mockups, and add the open questions from the last weekly to the checklist'

const writeOverPlex = async (canvas: HTMLElement, text: string) => {
  await userEvent.click(getButton(canvas, 'Ask Numen'))
  const field = within(canvas).getByRole('textbox', { name: 'Message to Numen' })
  await userEvent.type(field, text, { delay: null })
  return field
}

/** One line: the text and Send beside it. */
export const AShortMessage: Story = {
  play: async ({ canvasElement }) => {
    const field = await writeOverPlex(canvasElement, 'Move the review')
    await expect(field).toHaveValue('Move the review')
  },
}

/** Several lines: the text takes the whole width, and the buttons stand under it. */
export const ALongMessage: Story = {
  play: async ({ canvasElement }) => {
    const field = await writeOverPlex(canvasElement, LONG)
    await expect(field).toHaveValue(LONG)
  },
}

/** Collapsed, the message waits behind the agent button, and the views are back; the button opens it again. */
export const ADraft: Story = {
  play: async ({ canvasElement }) => {
    const field = await writeOverPlex(canvasElement, LONG)
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(getButton(canvasElement, 'Plex').closest('[inert]')).toBeNull())
    await expect(field).toHaveValue(LONG)
  },
}

/** In a chat Back is in the message field, beside Clear under a long text. */
export const ALongMessageInAChat: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Chats')
    await userEvent.click(canvas.getByRole('button', { name: /What we decided about sync/ }))
    await userEvent.type(canvas.getByRole('textbox', { name: 'Message to Numen' }), LONG, {
      delay: null,
    })
    await waitFor(() => expect(getButton(canvasElement, 'Back')).toBeVisible())
  },
}

/** A chat read to its end keeps the end above the message field while the message grows to its full height. */
export const TheEndOfAChatAboveALongMessage: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Chats')
    await userEvent.click(canvas.getByRole('button', { name: /What we decided about sync/ }))
    const page = within(await canvas.findByRole('region', { name: 'Page' }))
    const last = page.getAllByRole('button', { name: 'Undo' }).at(-1)!
    const field = canvas.getByRole('textbox', { name: 'Message to Numen' })
    const card = field.closest<HTMLElement>('.message-field')!
    last.scrollIntoView({ block: 'end' })
    const scroller = last.closest('.chat-page__turns')!
    scroller.scrollTop = scroller.scrollHeight
    const chatHeight = scroller.scrollHeight
    const cardHeight = card.offsetHeight

    await userEvent.type(field, `${LONG}. ${LONG}`, { delay: null })

    await expect(card.offsetHeight).toBeGreaterThan(cardHeight)
    await waitFor(() =>
      expect(scroller.scrollHeight - chatHeight).toBeGreaterThanOrEqual(
        card.offsetHeight - cardHeight,
      ),
    )
    await waitFor(() =>
      expect(scroller.scrollHeight - scroller.clientHeight - scroller.scrollTop).toBeLessThan(2),
    )
  },
}

const askInChat = async (canvasElement: HTMLElement, message: string) => {
  const canvas = within(canvasElement)
  await openView(canvasElement, 'Chats')
  await userEvent.click(canvas.getByRole('button', { name: /What we decided about sync/ }))
  await userEvent.type(canvas.getByRole('textbox', { name: 'Message to Numen' }), message, {
    delay: null,
  })
  await userEvent.click(getButton(canvasElement, 'Send to Numen'))
  return within(await canvas.findByRole('region', { name: 'Page' }))
}

/** The answer grows in the chat, and the spinner with the step of the agent stays under its last line. */
export const AnAnswerArrivesInAChat: Story = {
  play: async ({ canvasElement }) => {
    const page = await askInChat(canvasElement, 'What is still open before the beta?')
    await expect(await page.findByText('note read Launch checklist')).toBeVisible()
  },
}

/** A wikilink whose note was renamed or deleted is a link with a broken line under it. */
export const LinksOfAnAnswer: Story = {
  play: async ({ canvasElement }) => {
    const page = await askInChat(canvasElement, 'Tidy up the drafts')
    const dead = await page.findByRole('link', { name: 'Old packing list' })
    await expect(dead).toHaveAttribute('data-reaches', 'nothing')
  },
}
