/**
 * One request to the agent on the phone, over the vault of physics notes: the message is dictated and sent, and the
 * answer card says what the agent did.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getButton } from '@/testing/home'
import { NOTE_REQUEST_PARAMETERS, dictateNoteRequest } from '@/testing/home/fixtures/noteRequest'
import { createStoryTimer } from '@/testing/home/fixtures/storyTimer'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const words = createStoryTimer()

const meta: Meta = {
  title: 'Screens/Phone/Chats/Agent request',
  ...PHONE_STORY,
  parameters: { ...NOTE_REQUEST_PARAMETERS, timer: words.timer },
}

export default meta
type Story = StoryObj

const speakAndSend = async (canvas: HTMLElement) => {
  await dictateNoteRequest(canvas, words)
  await userEvent.click(getButton(canvas, 'Stop dictation'))
  await userEvent.click(getButton(canvas, 'Send to Numen'))
  await waitFor(() => expect(getButton(canvas, 'Undo')).toBeVisible())
  const card = getButton(canvas, 'Undo').closest<HTMLElement>('[role="status"]')
  if (!card) throw new Error('the answer has no card')
  return card
}

/** The message sent: the new note is in the plex, and the card says so, with Undo. */
export const Answered: Story = {
  play: async ({ canvasElement }) => {
    await speakAndSend(canvasElement)
    await waitFor(() =>
      expect(within(canvasElement).getByLabelText(/^Black holes, /u)).toBeVisible(),
    )
  },
}
