/** What the person said in a chat, in a bubble at the end of the line. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ARABIC, LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import MessageBubble from './MessageBubble.vue'

interface Knobs {
  text: string
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Messages/Message bubble',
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

/** Messages far too long, with nothing to break at, in Cyrillic and in Arabic wrap within four fifths of the line. */
export const AwkwardText: Story = {
  render: () => ({
    components: { MessageBubble },
    setup: () => ({ texts: [LONG, UNBREAKABLE, RUSSIAN, ARABIC] }),
    template: `
      <div style="display: flex; flex-direction: column; gap: 1rem; padding: 1.5rem">
        <MessageBubble v-for="text in texts" :key="text">{{ text }}</MessageBubble>
      </div>
    `,
  }),
}
