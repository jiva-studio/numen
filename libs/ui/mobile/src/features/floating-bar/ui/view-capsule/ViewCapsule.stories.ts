/** The capsule of views: the avatar, the views, and the marker that slides under the one in force. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import { AVATAR, VIEWS } from '../../fixtures/bar'
import type { BarView } from '../../types'
import ViewCapsule from './ViewCapsule.vue'

interface Knobs {
  views: readonly BarView[]
  current: string
  onOpen?: () => void
  onChange?: (id: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/View capsule',
  component: ViewCapsule,
  args: { views: VIEWS, current: 'map' },
  render: (args) => ({
    components: { ViewCapsule },
    setup: () => {
      const current = ref(args.current)
      const onChange = (id: string) => {
        current.value = id
        args.onChange?.(id)
      }
      return { args, current, onChange, avatar: AVATAR }
    },
    template: `
      <div style="padding: 2rem; background: linear-gradient(var(--numen-surface), var(--numen-edge))">
        <ViewCapsule :model-value="current" :views="args.views" :avatar="avatar" label="Views"
          @update:model-value="onChange" @open="args.onOpen?.()" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Three views, the first in force. */
export const AViewCapsule: Story = {}

/** One view. */
export const OneView: Story = { args: { views: VIEWS.slice(0, 1), current: 'map' } }

/** A view in force that is none of these: no marker. */
export const AViewNotAmongThem: Story = {
  args: { current: 'elsewhere' },
  play: async ({ canvasElement }) => {
    const nav = within(canvasElement).getByRole('navigation', { name: 'Views' })
    await expect(nav.querySelector('[aria-current]')).toBeNull()
  },
}

/** The capsule in the dark. */
export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByRole('button', { name: 'Map' })).toHaveAttribute(
      'aria-current',
      'page',
    )
  },
}

/** A tap puts a view in force and the marker follows. */
export const SwitchesTheView: Story = {
  args: { onChange: fn() },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Chats' }))
    await expect(args.onChange).toHaveBeenCalledWith('chats')
    await expect(canvas.getByRole('button', { name: 'Chats' })).toHaveAttribute(
      'aria-current',
      'page',
    )
    await expect(canvas.getByRole('button', { name: 'Map' })).not.toHaveAttribute('aria-current')
  },
}

/** The avatar opens what it stands for. */
export const OpensTheAvatar: Story = {
  args: { onOpen: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Garden, switch' }))
    await expect(args.onOpen).toHaveBeenCalledTimes(1)
  },
}
