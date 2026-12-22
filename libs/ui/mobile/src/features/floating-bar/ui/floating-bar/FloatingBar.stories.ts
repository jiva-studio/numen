/**
 * The floating bar of a phone screen: at rest, searching, writing, under a
 * page, and under a chat page with its message field pinned open. Everything
 * in the first story works: the views, the search, the agent button.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ChevronLeft, Pencil } from '@lucide/vue'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import { FloatingButton } from '@/shared/ui/floating-button'
import { AVATAR, VIEWS } from '../../fixtures/bar'
import { useListeningStandIn } from '../../fixtures/listening'
import { BAR_WORDS } from '../../fixtures/words'
import FloatingBar from './FloatingBar.vue'

interface Knobs {
  view: string
  isSearching: boolean
  isComposing: boolean
  hasPage: boolean
  isPinned: boolean
  onOpenAvatar?: () => void
  onSend?: (text: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Floating bar',
  component: FloatingBar,
  argTypes: { hasPage: { control: 'boolean' }, isPinned: { control: 'boolean' } },
  args: { view: 'map', isSearching: false, isComposing: false, hasPage: false, isPinned: false },
  render: (args) => ({
    components: { FloatingBar, FloatingButton, ChevronLeft, Pencil },
    setup: () => {
      const view = ref(args.view)
      const query = ref('')
      const isSearching = ref(args.isSearching)
      const message = ref('')
      const isComposing = ref(args.isComposing)
      const listen = useListeningStandIn(message)
      return {
        args,
        view,
        query,
        isSearching,
        message,
        isComposing,
        listen,
        views: VIEWS,
        avatar: AVATAR,
        words: BAR_WORDS,
      }
    },
    template: `
      <div style="display: flex; flex-direction: column; justify-content: flex-end; block-size: 100vh; background: linear-gradient(var(--numen-surface) 40%, var(--numen-edge))">
        <FloatingBar v-model:view="view" v-model:query="query" v-model:searching="isSearching"
          v-model:message="message" v-model:composing="isComposing"
          :views="views" :avatar="avatar" :words="words" :has-page="args.hasPage" :is-pinned="args.isPinned"
          @open-avatar="args.onOpenAvatar?.()" @send="args.onSend?.($event)" @record="listen">
          <template #page>
            <FloatingButton label="Back"><ChevronLeft :size="22" aria-hidden="true" /></FloatingButton>
            <FloatingButton v-if="!args.isPinned" label="Edit" text="Edit"><Pencil :size="20" aria-hidden="true" /></FloatingButton>
          </template>
        </FloatingBar>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** At rest: the capsule, the search button and the agent button. */
export const AFloatingBar: Story = {}

/** Searching: the field fills the bar. */
export const Searching: Story = { args: { isSearching: true } }

/** Writing a message: the field fills the bar. */
export const Writing: Story = { args: { isComposing: true } }

/** A message of several lines makes the bar higher, so what stands above the bar rises with it. */
export const AMessageOfSeveralLines: Story = {
  args: { isComposing: true },
  play: async ({ canvasElement }) => {
    const field = within(canvasElement).getByRole('textbox', { name: 'Message' })
    const bar = field.closest('.floating-bar')!
    const height = bar.getBoundingClientRect().height
    await userEvent.type(field, 'Group my notes by topic{enter}and by month{enter}and by place')
    await expect(bar.getBoundingClientRect().height).toBeGreaterThan(height)
    await expect(field.getBoundingClientRect().top).toBeGreaterThan(bar.getBoundingClientRect().top)
  },
}

/** Under a page: Back and Edit rise, the agent button stays. */
export const UnderAPage: Story = { args: { hasPage: true } }

/** Under a chat page: Back, and the message field open beside it from the start. */
export const UnderAChat: Story = {
  args: { hasPage: true, isPinned: true },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByRole('button', { name: 'Back' })).toBeVisible()
    await expect(canvas.getByRole('textbox', { name: 'Message' })).toBeVisible()
    await expect(canvas.queryByRole('button', { name: 'Close' })).toBeNull()
  },
}

export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByRole('navigation', { name: 'Views' })).toBeVisible()
  },
}

/** Opening the search moves the capsule aside; closing it brings the capsule back. */
export const SearchMovesTheCapsuleAside: Story = {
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
    await userEvent.click(canvas.getByRole('button', { name: 'Ask; hold to talk' }))
    const field = canvas.getByRole('textbox', { name: 'Message' })
    await waitFor(() => expect(field).toHaveFocus())
    await userEvent.type(field, 'Group my notes')
    await userEvent.click(canvas.getByRole('button', { name: 'Send; hold to talk' }))
    await expect(args.onSend).toHaveBeenCalledWith('Group my notes')
  },
}
