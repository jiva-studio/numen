/** What the person said in a chat, in a bubble at the end of the line. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import { ARABIC, LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import MessageBubble from './MessageBubble.vue'

interface Knobs {
  text: string
}

const meta: Meta<Knobs> = {
  title: 'Phone/Message bubble',
  component: MessageBubble,
  args: { text: 'What should I plant in March?' },
  render: (args) => ({
    components: { MessageBubble },
    setup: () => ({ args }),
    template: `<div style="display: flex; flex-direction: column; padding: 1.5rem"><MessageBubble>{{ args.text }}</MessageBubble></div>`,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A short question. */
export const AMessageBubble: Story = {}

/** A message far too long for one line wraps within four fifths of it. */
export const FarTooLong: Story = { args: { text: LONG } }

/** Cyrillic. */
export const OtherScripts: Story = { args: { text: RUSSIAN } }

/** Arabic, right to left. */
export const RightToLeft: Story = { args: { text: ARABIC } }

/** A word with nowhere to break still stays inside the bubble. */
export const Unbroken: Story = { args: { text: UNBREAKABLE } }

/** The bubble in the dark. */
export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByText('What should I plant in March?')).toBeVisible()
  },
}
