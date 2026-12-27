/** The pictures of a recording in a tab of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor } from 'storybook/test'
import { AudioLines } from '@lucide/vue'
import { renderRecording, SPOKEN } from '../fixtures/recording'
import { Playing } from './RecordingTab.manual.shots.stories'

const meta: Meta = {
  title: 'Screenshots/Desktop/Plugins/Media Viewer & Recorder',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

const LECTURE = { title: 'Lecture 4', icon: AudioLines }

/** The lecture playing in a tab of the window, beside the note it is about. */
export const InTheWindow: Story = {
  ...Playing,
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: LECTURE,
      note: 'after',
      share: 0.56,
      notePath: "Physics/Maxwell's demon.md",
      selected: 'Lectures/Lecture 4.mp3',
    },
    screenshot: [{ name: 'recording' }],
  },
  render: renderRecording(SPOKEN, true, true, 'h-full'),
}

/** The transcript of the lecture, a time against each paragraph, in a tab of the window. */
export const TranscriptInTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: LECTURE,
      otherTabs: [{ title: 'Lecture 5', icon: AudioLines }],
      selected: 'Lectures/Lecture 4.mp3',
    },
    screenshot: [{ name: 'transcript', plugin: 'engines-transcription' }],
  },
  render: renderRecording(SPOKEN, true, false, 'h-full'),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(canvasElement.querySelector('.cm-time')).not.toBeNull())
  },
}
