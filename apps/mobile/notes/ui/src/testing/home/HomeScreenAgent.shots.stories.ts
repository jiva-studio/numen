/** The request to the agent as the video shows it: tools/promo opens each story and takes the pictures. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor } from 'storybook/test'
import { getButton } from '@/testing/home'
import {
  NOTE_REQUEST_PARAMETERS,
  dictateNoteRequest,
  waitForEntropy,
} from '@/testing/home/fixtures/noteRequest'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = {
  title: 'Screenshots/Phone/Video/Agent',
  ...PHONE_STORY,
  parameters: NOTE_REQUEST_PARAMETERS,
}

export default meta
type Story = StoryObj

/** The vault opened on the phone at the note on entropy. */
export const TheVault: Story = {
  play: ({ canvasElement }) => waitForEntropy(canvasElement),
}

/** The dictation runs, and the words are in the message as they were heard. */
export const Speaking: Story = {
  play: async ({ canvasElement }) => {
    await dictateNoteRequest(canvasElement)
    await expect(getButton(canvasElement, 'Stop dictation')).toBeVisible()
  },
}

/** The dictation is stopped: the words stay in the message until Send is pressed. */
export const ReadyToSend: Story = {
  play: async ({ canvasElement }) => {
    await dictateNoteRequest(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Stop dictation'))
    await waitFor(() => expect(getButton(canvasElement, 'Send to Numen')).toBeVisible())
  },
}
