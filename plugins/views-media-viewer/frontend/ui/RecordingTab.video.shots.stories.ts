/** The recording tab the promo video films while a lecture is transcribed. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { createPlayer, createRecordings, PATH, SPOKEN } from '../fixtures/recording'
import type { Cue, Recordings } from '../types'
import RecordingTab from './RecordingTab.vue'

const meta: Meta = {
  title: 'Screenshots/Desktop/Video/Recording',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

const createTranscribedRecordings = (): Recordings => {
  let cues: readonly Cue[] = []
  let setWorking: (isWorking: boolean) => void = () => undefined
  return {
    ...createRecordings([], true),
    readTranscript: async () => cues,
    createText: async () => {
      setWorking(true)
      globalThis.addEventListener(
        'story:transcribed',
        () => {
          cues = SPOKEN
          setWorking(false)
        },
        { once: true },
      )
    },
    watchWork: (_, onChange) => {
      setWorking = onChange
      onChange(false)
      return () => undefined
    },
  }
}

/** A long lecture from its start, whose text comes after the button is pressed. */
export const Transcribed: Story = {
  render: () => ({
    components: { RecordingTab },
    setup: () => ({
      path: PATH,
      recordings: createTranscribedRecordings(),
      how: { audioPlayer: createPlayer(false, 0), plays: () => true },
    }),
    template: `<div class="numen h-screen bg-surface"><RecordingTab :path="path" :recordings="recordings" :how="how" /></div>`,
  }),
}
