/**
 * The floating bar of a phone screen: at rest, searching, writing, under a
 * page, under a chat page with its message field pinned open, and while a
 * dictation runs with a simulated voice. Everything in the first story works:
 * the views, the search, the agent button.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ChevronLeft, Pencil } from '@lucide/vue'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { LONG } from '@/shared/fixtures/prose'
import { FloatingButton } from '@/shared/ui/floating-button'
import { AVATAR, VIEWS } from '../../fixtures/bar'
import { LONG_MESSAGE, useSimulatedVoice, type VoiceScene } from '../../fixtures/voice'
import { BAR_WORDS } from '../../fixtures/words'
import FloatingBar from './FloatingBar.vue'

interface Knobs {
  view: string
  isSearching: boolean
  isComposing: boolean
  hasPage: boolean
  isPinned: boolean
  message?: string
  voice: VoiceScene
  onOpenAvatar?: () => void
  onSend?: (text: string) => void
}

const SILENT: VoiceScene = { stage: 'idle', text: '', error: null }

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Bar/Floating bar',
  component: FloatingBar,
  argTypes: {
    hasPage: { control: 'boolean' },
    isPinned: { control: 'boolean' },
    voice: { table: { disable: true } },
  },
  args: {
    view: 'map',
    isSearching: false,
    isComposing: false,
    hasPage: false,
    isPinned: false,
    voice: SILENT,
  },
  render: (args) => ({
    components: { FloatingBar, FloatingButton, ChevronLeft, Pencil },
    setup: () => {
      const view = ref(args.view)
      const query = ref('')
      const isSearching = ref(args.isSearching)
      const message = ref(args.message ?? '')
      const isComposing = ref(args.isComposing)
      const isPinned = ref(args.isPinned)
      const { status, record } = useSimulatedVoice(message, args.voice)
      return {
        args,
        view,
        query,
        isSearching,
        message,
        isComposing,
        isPinned,
        status,
        record,
        views: VIEWS,
        avatar: AVATAR,
        words: BAR_WORDS,
      }
    },
    template: `
      <div style="display: flex; flex-direction: column; justify-content: flex-end; block-size: 100vh; background: linear-gradient(var(--numen-surface) 40%, var(--numen-edge))">
        <button v-if="args.message" type="button" @click="isPinned = true">Open chat</button>
        <FloatingBar v-model:view="view" v-model:query="query" v-model:searching="isSearching"
          v-model:message="message" v-model:composing="isComposing"
          :views="views" :avatar="avatar" :words="words" :has-page="args.hasPage" :is-pinned="isPinned"
          :device="{ dictation: status }"
          @open-avatar="args.onOpenAvatar?.()" @send="args.onSend?.($event)" @record="record">
          <template v-if="isPinned" #lead>
            <button type="button" aria-label="Back" style="display: grid; place-items: center; inline-size: 2.75rem; block-size: 2.75rem; padding: 0; border: 0; background: transparent; color: var(--numen-ink)">
              <ChevronLeft :size="24" aria-hidden="true" />
            </button>
          </template>
          <template #page>
            <FloatingButton label="Back"><ChevronLeft :size="22" aria-hidden="true" /></FloatingButton>
            <FloatingButton v-if="!isPinned" label="Edit" text="Edit"><Pencil :size="20" aria-hidden="true" /></FloatingButton>
          </template>
        </FloatingBar>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/**
 * At rest: the capsule, the search button and the agent button. To dictate, tap the agent button, tap the microphone,
 * listen for 20 seconds, tap stop and send, or hold the agent button and talk.
 */
export const AFloatingBar: Story = {}

/** Searching: the field fills the bar. */
export const Searching: Story = { args: { isSearching: true } }

/** Writing a message: the field fills the bar. */
export const Writing: Story = { args: { isComposing: true } }

/** A message of several lines makes the bar higher, so what is above the bar moves up with it. */
export const AMessageOfSeveralLines: Story = {
  args: { isComposing: true },
  play: async ({ canvasElement }) => {
    const field = within(canvasElement).getByRole('textbox', { name: 'Message' })
    await userEvent.type(field, 'Group my notes by topic{enter}and by month{enter}and by place')
    await expect(field).toHaveValue('Group my notes by topic\nand by month\nand by place')
  },
}

/** Under a page: Back and Edit rise, the agent button stays. */
export const UnderAPage: Story = { args: { hasPage: true } }

/** Under a chat page: the message field open from the start, with Back in it. */
export const UnderAChat: Story = {
  args: { hasPage: true, isPinned: true },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByRole('textbox', { name: 'Message' })).toBeVisible()
    await expect(canvas.getByRole('button', { name: 'Back' })).toBeVisible()
  },
}

/** The dictation runs and no word is recognized yet. */
export const ListeningWithNoWordsYet: Story = {
  args: { isComposing: true, voice: { ...SILENT, stage: 'recording' } },
}

/** The dictation runs with more words than six lines hold: the last ones are in sight above the waves. */
export const ListeningWithAFullField: Story = {
  args: { isComposing: true, voice: { ...SILENT, stage: 'recording', text: LONG_MESSAGE } },
}

/** Stopped, and the final text is on its way: the waves run flat and the button waits. */
export const FinishingADictation: Story = {
  args: {
    isComposing: true,
    voice: { ...SILENT, stage: 'finishing', text: 'Add a note about the seeds for next spring' },
  },
}

/** The dictation could not start. */
export const ADictationThatFailed: Story = {
  args: { isComposing: true, voice: { ...SILENT, error: 'Could not use the microphone.' } },
}

/** Opening the search moves the capsule aside; closing it brings the capsule back. */
export const SearchMovesTheCapsuleAside: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const capsule = canvas.getByRole('navigation', { name: 'Views' })
    await userEvent.click(canvas.getByRole('button', { name: 'Search' }))
    await expect(capsule.closest('[inert]')).not.toBeNull()
    await waitFor(() => expect(canvas.getByRole('searchbox')).toHaveFocus())
    await userEvent.click(canvas.getByRole('button', { name: 'Close search' }))
    await waitFor(() => expect(capsule.closest('[inert]')).toBeNull())
    await waitFor(() => expect(capsule).toBeVisible())
  },
}

/** The views switch, the avatar is handed on, and a message is sent. */
export const SwitchesOpensAndSends: Story = {
  tags: ['behavior'],
  args: { onOpenAvatar: fn(), onSend: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Chats' }))
    await expect(canvas.getByRole('button', { name: 'Chats' })).toHaveAttribute(
      'aria-current',
      'page',
    )
    await userEvent.click(canvas.getByRole('button', { name: 'Garden, switch' }))
    await expect(args.onOpenAvatar).toHaveBeenCalledTimes(1)
    await userEvent.click(canvas.getByRole('button', { name: 'Ask' }))
    const field = canvas.getByRole('textbox', { name: 'Message' })
    await userEvent.type(field, 'Group my notes')
    await userEvent.click(canvas.getByRole('button', { name: 'Send' }))
    await expect(args.onSend).toHaveBeenCalledWith('Group my notes')
  },
}

/** A chat opened over a long draft that was left scrolled to its start shows the end of the draft. */
export const AChatOpensAtTheEndOfADraft: Story = {
  tags: ['behavior'],
  args: { isComposing: true, message: [LONG, LONG, LONG].join(' ') },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const field = canvas.getByRole<HTMLTextAreaElement>('textbox', { name: 'Message' })
    await waitFor(() => expect(field.scrollHeight).toBeGreaterThan(field.clientHeight + 1))
    field.focus()
    field.scrollTop = 0
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(field.closest('[inert]')).not.toBeNull())
    await userEvent.click(canvas.getByRole('button', { name: 'Open chat' }))
    await waitFor(() => expect(field.closest('[inert]')).toBeNull())
    await waitFor(() =>
      expect(
        field.scrollHeight - field.clientHeight - field.scrollTop,
        'pixels below the visible part',
      ).toBeLessThanOrEqual(1),
    )
  },
}
