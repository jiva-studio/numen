/** A dictated request to the agent on the phone, over the vault of physics notes: the phone it runs on, and its steps. */
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { NOTE_REQUEST, PHYSICS, createNoteAgent } from './physics'
import { getButton } from './steps'
import type { StoryTimer } from './storyTimer'

/** The parameters of a story of the request. */
export const NOTE_REQUEST_PARAMETERS = {
  trouble: { health: [] },
  onPhone: [PHYSICS],
  heard: NOTE_REQUEST,
  createAgent: createNoteAgent,
}

/** Waits until Plex draws the note on entropy, which the vault opens with. */
export const waitForEntropy = async (canvas: HTMLElement) => {
  const plex = within(within(canvas).getByRole('region', { name: 'Plex' }))
  await waitFor(() => expect(plex.getByLabelText('Entropy, focus')).toBeVisible())
}

/**
 * Opens the message field and dictates the request; the dictation still runs. The words come at the pace of speech, or
 * one after another at once where the story gives the timer they arrive on.
 */
export const dictateNoteRequest = async (canvas: HTMLElement, words?: StoryTimer) => {
  await waitForEntropy(canvas)
  await userEvent.click(getButton(canvas, 'Ask Numen'))
  await userEvent.click(getButton(canvas, 'Start dictation'))
  await words?.runAll()
  const field = within(canvas).getByRole('textbox', { name: 'Message to Numen' })
  await waitFor(() => expect(field).toHaveValue(NOTE_REQUEST), { timeout: 15_000 })
}
