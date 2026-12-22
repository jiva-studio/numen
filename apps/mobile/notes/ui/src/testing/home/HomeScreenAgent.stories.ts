/**
 * One request to the agent on the phone, step by step, over the vault of physics notes: the words heard while the
 * agent button is held, the message ready to send, and the answer card.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getButton } from '@/testing/home'
import { BOOK_REQUEST, PHYSICS, createReadingAgent } from '@/testing/home/fixtures/physics'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = {
  title: 'Phone/Home screen/Agent',
  ...PHONE_STORY,
  parameters: {
    trouble: { health: [] },
    onPhone: [PHYSICS],
    heard: BOOK_REQUEST,
    createAgent: createReadingAgent,
  },
}

export default meta
type Story = StoryObj

const FIRST_WORDS = 'Add On Heat'

const waitForPlex = async (canvas: HTMLElement) => {
  const plex = within(within(canvas).getByRole('region', { name: 'Plex' }))
  await waitFor(() => expect(plex.getByLabelText('Entropy, focus')).toBeVisible())
}

/** Holds the agent button until the phone has heard the words, and returns the button. */
const holdAndSpeak = async (canvas: HTMLElement, heard = BOOK_REQUEST) => {
  await waitForPlex(canvas)
  const agent = getButton(canvas, 'Ask Numen; hold to talk')
  const user = userEvent.setup()
  await user.pointer({ keys: '[MouseLeft>]', target: agent })
  const field = within(canvas).getByRole('textbox', { name: 'Message to Numen' })
  await waitFor(() => expect(field).toHaveValue(heard), { timeout: 15_000 })
  return { user, agent }
}

/** Says the request, sends it, and returns the card of the answer. */
const speakAndSend = async (canvas: HTMLElement) => {
  const { user, agent } = await holdAndSpeak(canvas)
  await user.pointer({ keys: '[/MouseLeft]', target: agent })
  await userEvent.click(getButton(canvas, 'Send to Numen; hold to talk'))
  await waitFor(() => expect(getButton(canvas, 'Undo')).toBeVisible())
  const card = getButton(canvas, 'Undo').closest<HTMLElement>('[role="status"]')
  if (!card) throw new Error('the answer has no card')
  return card
}

/** The vault opened on the phone at the note on entropy. */
export const TheVault: Story = {
  play: ({ canvasElement }) => waitForPlex(canvasElement),
}

/** The agent button held, and only the first words heard. */
export const StartingToSpeak: Story = {
  parameters: { heard: FIRST_WORDS },
  play: async ({ canvasElement }) => {
    await holdAndSpeak(canvasElement, FIRST_WORDS)
  },
}

/** The agent button held, and the words in the message as they were heard. */
export const Speaking: Story = {
  play: async ({ canvasElement }) => {
    await holdAndSpeak(canvasElement)
  },
}

/** The button let go: the words stay in the message, and Send waits. */
export const ReadyToSend: Story = {
  play: async ({ canvasElement }) => {
    const { user, agent } = await holdAndSpeak(canvasElement)
    await user.pointer({ keys: '[/MouseLeft]', target: agent })
    await waitFor(() =>
      expect(getButton(canvasElement, 'Send to Numen; hold to talk')).toBeVisible(),
    )
  },
}

/** The message sent: the card says what the agent changed, with Undo. */
export const Answered: Story = {
  play: async ({ canvasElement }) => {
    await speakAndSend(canvasElement)
  },
}
