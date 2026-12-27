/** The agent tab the promo video films while a question is answered word by word. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor, within } from 'storybook/test'
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { Bot } from '@lucide/vue'
import { createPaneTab } from '../fixtures/agentTab'
import { useAgentConversation, type AgentTabState } from '../model/useAgentConversation'
import type { Conversation } from '../thread'
import type { AgentTabDeps, Turn } from '../types'

const meta = {
  title: 'Screenshots/Desktop/Video/Agent',
  parameters: { layout: 'fullscreen' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

const ENTROPY_ANSWER = [
  'Two things, and one idea that joins them.',
  '[[Entropy]] counts the ways a state could have been made. The more ways there are, the less you know about the one in front of you.',
  '[[Shannon entropy]] counts how much a message can still tell you. A message you expected tells you nothing.',
  "[[Landauer's principle]] connects them: clearing memory costs heat.",
  "[[Maxwell's demon]] is your example. It sorts molecules for free, until it has to forget what it learned.",
  'One question is still open in your notes: does [[Free energy]] belong under [[Entropy]] or beside it?',
].join('\n\n')

/** The event that brings the next word of the answer. */
const NEXT_WORD = 'story:next-word'

const createSpokenState = (deps: AgentTabDeps): AgentTabState => {
  const words = ENTROPY_ANSWER.match(/(?:\[\[[^\]]+\]\]|\S)+\s*/gu) ?? []
  const turns = ref<Turn[]>([])
  const isAnswerPending = ref(false)
  let said = 0
  const conversation: Conversation = {
    turns,
    isAnswerPending,
    ask: async (text) => {
      turns.value = [{ id: 'a', voice: 'prompt', text }]
      isAnswerPending.value = true
    },
    getSourcePath: () => null,
    stop: () => undefined,
  }
  const sayNextWord = () => {
    said += 1
    const text = words.slice(0, said).join('')
    turns.value = [turns.value[0]!, { id: 'b', voice: 'response', text }]
    isAnswerPending.value = said < words.length
  }
  onMounted(() => window.addEventListener(NEXT_WORD, sayNextWord))
  onBeforeUnmount(() => window.removeEventListener(NEXT_WORD, sayNextWord))
  return useAgentConversation(conversation, deps)
}

/** The agent beside a note, ready for a question about the vault. */
export const ReadyForAQuestion: Story = {
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Agent', icon: Bot },
      note: 'before',
      share: 0.45,
      notePath: 'Physics/Entropy.md',
    },
  },
  render: () => ({ components: { Tab: createPaneTab(createSpokenState) }, template: '<Tab />' }),
  play: async ({ canvasElement }) => {
    const field = within(canvasElement).getByPlaceholderText('Ask about the vault')
    await waitFor(() => expect(field).toBeVisible())
  },
}
