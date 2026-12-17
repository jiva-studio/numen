/** A round button that floats over a phone screen: glass, the accent, the alarm, and a pill with text. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ChevronLeft, Pencil } from '@lucide/vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import FloatingButton from './FloatingButton.vue'
import type { FloatingTone } from './FloatingButton.types'

interface Knobs {
  tone: FloatingTone
  text: string
  onClick?: () => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Floating button',
  component: FloatingButton,
  argTypes: {
    tone: { control: 'inline-radio', options: ['glass', 'accent', 'alarm'] },
    text: { control: 'text' },
  },
  args: { tone: 'glass', text: '' },
  render: (args) => ({
    components: { FloatingButton, ChevronLeft, Pencil },
    setup: () => ({ args }),
    template: `
      <div style="display: grid; place-items: center; block-size: 100vh; background: linear-gradient(var(--numen-surface), var(--numen-edge))">
        <FloatingButton :tone="args.tone" :text="args.text" label="Back" @click="args.onClick?.()">
          <Pencil v-if="args.text" :size="20" aria-hidden="true" />
          <ChevronLeft v-else :size="22" aria-hidden="true" />
        </FloatingButton>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Glass over the screen, an icon alone. */
export const AFloatingButton: Story = {}

/** Filled with the accent, with no shadow, as inside a message field. */
export const Accent: Story = { args: { tone: 'accent' } }

/** Filled with the alarm, as while recording. */
export const Alarm: Story = { args: { tone: 'alarm' } }

/** A pill holding an icon and a text. */
export const WithText: Story = { args: { text: 'Edit' } }

/** A text far too long for a pill. */
export const FarTooLong: Story = { args: { text: 'Edit the whole of this page now' } }

/** Glass in the dark. */
export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByRole('button', { name: 'Back' })).toBeVisible()
  },
}

/** A tap is passed on. */
export const PassesATapOn: Story = {
  args: { onClick: fn() },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Back' }))
    await expect(args.onClick).toHaveBeenCalledTimes(1)
  },
}
