/**
 * One request to the agent on the phone, step by step, over the vault of physics notes: the words as they are
 * heard, the message ready to send, and the answer card.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getButton } from '@/testing/home'
import { NOTE_REQUEST, PHYSICS, createNoteAgent } from '@/testing/home/fixtures/physics'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = {
  title: 'Phone/Home screen/Agent',
  ...PHONE_STORY,
  parameters: {
    trouble: { health: [] },
    onPhone: [PHYSICS],
    heard: NOTE_REQUEST,
    createAgent: createNoteAgent,
  },
}

export default meta
type Story = StoryObj

const waitForPlex = async (canvas: HTMLElement) => {
  const plex = within(within(canvas).getByRole('region', { name: 'Plex' }))
  await waitFor(() => expect(plex.getByLabelText('Entropy, focus')).toBeVisible())
}

const dictate = async (canvas: HTMLElement) => {
  await waitForPlex(canvas)
  await userEvent.click(getButton(canvas, 'Ask Numen'))
  await userEvent.click(getButton(canvas, 'Start dictation'))
  const field = within(canvas).getByRole('textbox', { name: 'Message to Numen' })
  await waitFor(() => expect(field).toHaveValue(NOTE_REQUEST), { timeout: 15_000 })
}

const speakAndSend = async (canvas: HTMLElement) => {
  await dictate(canvas)
  await userEvent.click(getButton(canvas, 'Stop dictation'))
  await userEvent.click(getButton(canvas, 'Send to Numen'))
  await waitFor(() => expect(getButton(canvas, 'Undo')).toBeVisible())
  const card = getButton(canvas, 'Undo').closest<HTMLElement>('[role="status"]')
  if (!card) throw new Error('the answer has no card')
  return card
}

/** The vault opened on the phone at the note on entropy. */
export const TheVault: Story = {
  play: ({ canvasElement }) => waitForPlex(canvasElement),
}

/** The dictation runs, and the words are in the message as they were heard. */
export const Speaking: Story = {
  play: async ({ canvasElement }) => {
    await dictate(canvasElement)
    await expect(getButton(canvasElement, 'Stop dictation')).toBeVisible()
  },
}

/** The dictation is stopped: the words stay in the message until Send is pressed. */
export const ReadyToSend: Story = {
  play: async ({ canvasElement }) => {
    await dictate(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Stop dictation'))
    await waitFor(() => expect(getButton(canvasElement, 'Send to Numen')).toBeVisible())
  },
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
