/** The pictures of the recording tab in the manual and on the landing page. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor, within } from 'storybook/test'
import { renderRecording, SAID, SPOKEN } from '../fixtures/recording'
import { t } from '../lib/t'

const meta: Meta = {
  title: 'Screenshots/Desktop/Manual/Recording',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/** A lecture playing, with the words heard in it under the player. */
export const Playing: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'recording', app: 'docs' },
      { name: 'window-audio', app: 'landing' },
    ],
  },
  render: renderRecording(SPOKEN, true, true),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await waitFor(() => expect(canvas.getByText(SAID[0]!)).toBeVisible())
    // The line at the player's current time is drawn as current.
    const current = canvasElement.querySelector('.cm-line.cm-current')
    await expect(current?.textContent).toBe(SAID[5])
  },
}

/** A recording nothing has written down, and the run that would. */
export const NoTranscript: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'transcribe', app: 'docs', drawn: 5_000 },
      { name: 'window-transcript', app: 'landing', drawn: 5_000 },
    ],
  },
  render: renderRecording([], true, false),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await waitFor(() =>
      expect(canvas.getByRole('button', { name: t('media.transcribe') })).toBeVisible(),
    )
  },
}
