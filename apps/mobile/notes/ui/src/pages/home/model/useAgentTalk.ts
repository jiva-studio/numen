import { computed, onMounted, ref, watch, type Ref } from 'vue'
import { browserClock, reportFailure, runInBackground } from '@numen/ui'
import type { IdentityApi } from '@/entities/identity'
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

/**
 * What the talk with the agent on the home screen works with: `message` is the text of the floating bar, and
 * `saveNote` writes the edits of the open note and resolves to false once it reported why it could not. `leaveNote`
 * does so before another page opens, and resolves to whether it can open.
 */
interface AgentTalkOptions {
  readonly agent: Agent
  readonly chats: readonly Chat[]
  readonly vaultId: string
  readonly identity: IdentityApi
  readonly pages: ReturnType<typeof usePage>
  readonly message: Ref<string>
  readonly getScreen: () => AgentScreenContext | undefined
  readonly saveNote: () => Promise<boolean>
  readonly leaveNote: () => Promise<boolean>
  readonly onError: (text: string) => void
}

/**
 * The chats with the agent on the home screen and the model it answers with. A message goes to the chat open on the
 * page, if any, and only once the phone holds an identity, which Numen Compute needs; on a phone with none Numen
 * Sync opens, where the identity is made, and the message goes back to the bar. The edits of the open note are saved
 * before the agent is asked, and the message goes back to the bar when they cannot be. A message carries what was on
 * the screen when it was sent. `isChoosing` is the sheet of models, read again each time it opens.
 */
export function useAgentTalk(options: AgentTalkOptions) {
  const { pages } = options
  const models = useAgentModels(options.agent.listModels)
  const talk = useChats({
    initial: options.chats,
    ask: options.agent.ask,
    undo: options.agent.undo,
    now: CHAT_WORDS.now,
    vaultId: options.vaultId,
    getModel: models.getModel,
    clock: browserClock,
  })
  const isChoosing = ref(false)

  async function loadModelsWhenSignedIn(): Promise<void> {
    if (models.models.value.length > 0) return
    const identity = await options.identity.getIdentity()
    if (identity.ok && identity.value !== undefined) await models.load()
  }

  async function loadForDisplay(): Promise<void> {
    await models.load()
    const problem = models.problem.value
    if (problem && (!isChoosing.value || models.models.value.length > 0)) options.onError(problem)
  }

  onMounted(() => runInBackground(loadModelsWhenSignedIn(), reportFailure))
  watch(
    () => pages.page.value?.kind,
    (kind, previous) => {
      if (previous === 'sync' && kind !== 'sync')
        runInBackground(loadModelsWhenSignedIn(), reportFailure)
    },
  )

  async function sendTo(text: string): Promise<void> {
    const startedAt = browserClock.now()
    const inChat = getPageChatId(pages.page.value)
    const screen = options.getScreen()
    if (!(await options.saveNote())) {
      options.message.value = text
      return
    }
    const identity = await options.identity.getIdentity()
    if (identity.ok && identity.value === undefined) {
      options.message.value = text
      pages.open({ kind: 'sync' })
      return
    }
    talk.send(text, inChat, { startedAt, screen })
  }

  async function openChat(chatId: string): Promise<void> {
    if (!(await options.leaveNote())) return
    const screen = options.getScreen()
    const origin = screen && { ...screen, isPrevious: true as const }
    talk.dismiss()
    talk.remember(chatId)
    pages.open({ kind: 'chat', id: chatId, origin })
    if (models.models.value.length === 0) runInBackground(loadForDisplay(), reportFailure)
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
    send: (text: string): void => runInBackground(sendTo(text), reportFailure),
    /**
     * Opens the chat on the page in place of the card once the open note is left, and reads the models for the name of
     * the one in use. The chat keeps what was on the screen, which over the list of chats is nothing.
     */
    openChat: (chatId: string): void => runInBackground(openChat(chatId), reportFailure),
    chooseModel: (): void => {
      isChoosing.value = true
      runInBackground(loadForDisplay(), reportFailure)
    },
  }
}
