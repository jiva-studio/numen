/**
 * One request to the agent on the phone, step by step, over the vault of physics notes: the words heard while the
 * agent button is held, the message ready to send, the answer card, and the note the agent changed.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getButton, openView } from '@/testing/home'
import { COIN_REQUEST, PHYSICS, createCoinAgent } from '@/testing/home/fixtures/physics'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = {
  title: 'Phone/Home screen/Agent',
  ...PHONE_STORY,
  parameters: {
    trouble: { health: [] },
    onPhone: [PHYSICS],
    heard: COIN_REQUEST,
    createAgent: createCoinAgent,
  },
}

export default meta
type Story = StoryObj

const waitForPlex = async (canvas: HTMLElement) => {
  const plex = within(within(canvas).getByRole('region', { name: 'Plex' }))
  await waitFor(() => expect(plex.getByLabelText('Entropy, focus')).toBeVisible())
}

/** Holds the agent button until the phone has heard the whole request, and returns the button. */
const holdAndSpeak = async (canvas: HTMLElement) => {
  await waitForPlex(canvas)
  const agent = getButton(canvas, 'Ask Numen; hold to talk')
  const user = userEvent.setup()
  await user.pointer({ keys: '[MouseLeft>]', target: agent })
  const field = within(canvas).getByRole('textbox', { name: 'Message to Numen' })
  await waitFor(() => expect(field).toHaveValue(COIN_REQUEST), { timeout: 15_000 })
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

/** The note on entropy opened after the answer, with the line the agent added. */
export const TheChangedNote: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const card = await speakAndSend(canvasElement)
    await userEvent.click(getButton(card, 'Close'))
    await openView(canvasElement, 'Notes')
    await userEvent.click(canvas.getAllByRole('button', { name: /^Entropy/ })[0])
    const line = await canvas.findByText('A fair coin has one bit')
    // The line comes to rest above the floating buttons.
    line.style.scrollMarginBlockEnd = '9rem'
    line.scrollIntoView({ block: 'end' })
    await expect(line).toBeVisible()
  },
}
