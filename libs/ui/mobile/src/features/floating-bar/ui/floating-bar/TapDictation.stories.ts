/**
 * A dictation started and stopped by a tap, in the floating bar of a phone.
 * The first story works from the first tap to the sent message with a
 * simulated voice; the others each keep one state, and only the waves move.
 * The theme, the phone and the size are in the toolbar.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { DARK } from '@/shared/fixtures/theme'
import { AVATAR, VIEWS } from '../../fixtures/bar'
import { LONG_MESSAGE, useSimulatedVoice, type VoiceScene } from '../../fixtures/voice'
import { BAR_WORDS } from '../../fixtures/words'
import FloatingBar from './FloatingBar.vue'

interface Knobs extends VoiceScene {
  isOpen: boolean
  canDictateMore: boolean
  onSend?: (text: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Tap dictation',
  component: FloatingBar,
  argTypes: { canDictateMore: { control: 'boolean' } },
  args: { isOpen: true, canDictateMore: false, stage: 'idle', text: '', error: null },
  render: (args) => ({
    components: { FloatingBar },
    setup: () => {
      const view = ref('map')
      const query = ref('')
      const isSearching = ref(false)
      const message = ref('')
      const isComposing = ref(args.isOpen)
      const { status, record } = useSimulatedVoice(message, args)
      return {
        args,
        view,
        query,
        isSearching,
        message,
        isComposing,
        status,
        record,
        views: VIEWS,
        avatar: AVATAR,
        words: BAR_WORDS,
      }
    },
    template: `
      <div style="display: flex; flex-direction: column; justify-content: flex-end; block-size: 100vh; background: linear-gradient(var(--numen-surface) 40%, var(--numen-edge))">
        <FloatingBar v-model:view="view" v-model:query="query" v-model:searching="isSearching"
          v-model:message="message" v-model:composing="isComposing"
          :views="views" :avatar="avatar" :words="words" :device="{ dictation: status }"
          :can-dictate-more="args.canDictateMore"
          @send="args.onSend?.($event)" @record="record" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** The whole path by hand: tap the chat button, tap the microphone, listen for 20 seconds, tap stop, send. */
export const TryIt: Story = { args: { isOpen: false } }

/** The whole path with a microphone that stays beside the send button, so a second dictation adds to the text. */
export const TryItWithAMicrophoneBesideSend: Story = {
  args: { isOpen: false, canDictateMore: true },
}

/** Open and empty: no focus in the field, and the button starts a dictation. */
export const OpenAndEmpty: Story = {}

/** The dictation runs and no word is recognized yet. */
export const ListeningWithNoWordsYet: Story = { args: { stage: 'recording' } }

/** One line of recognized words over the waves. */
export const ListeningWithOneLine: Story = {
  args: { stage: 'recording', text: 'Add a note about the seeds' },
}

/** More words than six lines hold: the last ones are in sight. */
export const ListeningWithAFullField: Story = { args: { stage: 'recording', text: LONG_MESSAGE } }

/** The same in the dark. */
export const ListeningInTheDark: Story = {
  globals: DARK,
  args: { stage: 'recording', text: LONG_MESSAGE },
}

/** Stopped, and the final text is on its way: the waves run flat and the button waits. */
export const Finishing: Story = {
  args: { stage: 'finishing', text: 'Add a note about the seeds for next spring' },
}

/** Stopped with text: the button sends. */
export const StoppedWithText: Story = {
  args: { text: 'Add a note about the seeds for next spring. We need two rows of peas.' },
}

/** Stopped with text, and the microphone beside the send button. */
export const StoppedWithTextAndAMicrophone: Story = {
  args: {
    text: 'Add a note about the seeds for next spring. We need two rows of peas.',
    canDictateMore: true,
  },
}

/** The dictation could not start. */
export const AnError: Story = { args: { error: 'Could not use the microphone.' } }
