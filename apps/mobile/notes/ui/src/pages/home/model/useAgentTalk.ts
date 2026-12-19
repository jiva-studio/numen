import { computed, onMounted, ref } from 'vue'
import { browserClock, reportFailure, runInBackground } from '@numen/ui'
import {
  CHAT_WORDS,
  useAgentModels,
  useChats,
  type Agent,
  type AgentScreenContext,
  type Chat,
} from '@/features/agent-chat'
import { getPageChatId } from '../lib/home'
import type { usePage } from './usePage'

/** What the talk with the agent on the home screen works with. */
interface AgentTalkOptions {
  readonly agent: Agent
  readonly chats: readonly Chat[]
  readonly vaultId: string
  readonly pages: ReturnType<typeof usePage>
  readonly getScreen: () => AgentScreenContext | undefined
  readonly onError: (text: string) => void
}

/**
 * The chats with the agent on the home screen and the model it answers with. A message goes to the chat open on the
 * page, if any; on a phone with no identity, the first request of Numen Compute makes one. `isChoosing` is the sheet
 * of models, read again each time it opens.
 */
export function useAgentTalk(options: AgentTalkOptions) {
  const { pages } = options
  const models = useAgentModels(options.agent.listModels)
  const talk = useChats({
    initial: options.chats,
    ask: options.agent.ask,
    now: CHAT_WORDS.now,
    vaultId: options.vaultId,
    getModel: models.getModel,
    clock: browserClock,
  })
  const isChoosing = ref(false)

  async function loadForDisplay(): Promise<void> {
    await models.load()
    const problem = models.problem.value
    if (problem && (!isChoosing.value || models.models.value.length > 0)) options.onError(problem)
  }

  onMounted(() => runInBackground(models.load(), reportFailure))

  function sendTo(text: string): void {
    talk.send(text, getPageChatId(pages.page.value), {
      startedAt: browserClock.now(),
      screen: options.getScreen(),
    })
  }

  return {
    talk,
    models,
    isChoosing,
    inUse: computed(() => models.chosen.value ?? models.models.value.at(0) ?? null),
    /** The reply the agent is giving now in the chat, if it is giving one there. */
    getLive: (chatId: string) => {
      const live = talk.live.value
      return live?.chatId === chatId ? live.turn : null
    },
    send: sendTo,
    /** Opens the chat on the page in place of the card, and reads the models for the name of the one in use. */
    openChat: (chatId: string): void => {
      talk.dismiss()
      talk.remember(chatId)
      pages.open({ kind: 'chat', id: chatId })
      if (models.models.value.length === 0) runInBackground(loadForDisplay(), reportFailure)
    },
    chooseModel: (): void => {
      isChoosing.value = true
      runInBackground(loadForDisplay(), reportFailure)
    },
  }
}
