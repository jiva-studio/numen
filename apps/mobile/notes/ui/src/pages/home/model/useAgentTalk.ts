import { computed, onMounted, shallowReactive, watch, type Ref } from 'vue'
import { browserClock, reportFailure, runInBackground } from '@numen/ui'
import { asFailure, asValue } from '@numen/result'
import type { Timer } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import type { IdentityApi } from '@/entities/identity'
import {
  CHAT_WORDS,
  createAgentModel,
  getChatRows,
  useChats,
  useChatSubscription,
  type Agent,
  type AgentScreenContext,
  type Chat,
  type ChatHistoryApi,
  type ChatListRow,
  type ChatTarget,
} from '@/features/agent-chat'
import type { NavigationStack } from '@/shared/model/navigationStack'
import { getPageChatId, type HomePage } from '../lib/home'
import { createChatLinkOpener } from './createChatLinkOpener'

/**
 * What the talk with the agent on the home screen works with: `message` is the text of the floating bar, and
 * `saveNote` writes the edits of the open note and resolves to false once it reported why it could not. `leaveNote`
 * does so before another page opens, and resolves to whether it can open.
 */
interface AgentTalkOptions {
  readonly agent: Agent & {
    readonly createChatHistory?: () => ChatHistoryApi
  }
  readonly timer: Timer
  readonly onError: (reason: string) => void
  readonly openFile: (path: string) => void
  readonly chats: readonly Chat[]
  readonly vaultId: string
  readonly identity: IdentityApi
  readonly stack: NavigationStack<HomePage>
  readonly message: Ref<string>
  readonly getScreen: () => AgentScreenContext | undefined
  readonly saveNote: () => Promise<boolean>
  readonly leaveNote: () => Promise<boolean>
}

/**
 * The chats with the agent on the home screen and the model it answers with. A message goes to the chat open on the
 * page, if any, and only once the phone holds an identity, which Numen Compute needs; on a phone with none Numen
 * Sync opens, where the identity is made, and the message goes back to the bar. The edits of the open note are saved
 * before the agent is asked, and the message goes back to the bar when they cannot be. A message carries what was on
 * the screen when it was sent.
 */
export function useAgentTalk(options: AgentTalkOptions) {
  const { stack } = options
  const model = createAgentModel(options.agent.listModels)
  const history = options.agent.createChatHistory?.()
  const talk = useChats({
    history,
    searchHistory: options.agent.searchHistory,
    initial: options.chats,
    ask: options.agent.ask,
    undo: options.agent.undo,
    readRunReplies: options.agent.readRunReplies,
    onRejected: (text, reason) => {
      // The person may have written more while the message was being prepared.
      options.message.value = [text, options.message.value].filter(Boolean).join('\n')
      if (reason) options.onError(reason)
    },
    now: CHAT_WORDS.now,
    vaultId: options.vaultId,
    getModel: model.getModel,
    clock: browserClock,
  })
  const { archive } = talk
  if (archive && history) useChatUpdates(options, archive, history)
  const navigation = createChatNavigation(options, talk)
  /** The sheets over the list of chats: whether its options are open, and the chat whose menu is. */
  const sheets = shallowReactive<{ isOptionsOpen: boolean; row?: ChatListRow | undefined }>({
    isOptionsOpen: false,
  })
  const list = computed(() => ({
    sheets,
    rows: archive
      ? getChatRows(archive.catalogue.page.value?.chats ?? [], archive.catalogue.order.value.sort)
      : talk.chats.value,
    archive,
  }))

  async function loadModelWhenSignedIn(): Promise<void> {
    const identity = await options.identity.getIdentity()
    if (identity.ok && identity.value !== undefined) await model.getModel()
  }

  onMounted(() => runInBackground(loadModelWhenSignedIn(), reportFailure))
  watch(
    () => stack.top.value?.kind,
    (kind, previous) => {
      if (previous === 'sync' && kind !== 'sync')
        runInBackground(loadModelWhenSignedIn(), reportFailure)
    },
  )

  async function sendTo(text: string): Promise<void> {
    const startedAt = browserClock.now()
    const inChat = getPageChatId(stack.top.value)
    const screen = options.getScreen()
    if (!(await options.saveNote())) {
      options.message.value = text
      return
    }
    const identity = await options.identity.getIdentity()
    if (identity.ok && identity.value === undefined) {
      options.message.value = text
      if (await options.leaveNote()) stack.push({ kind: 'sync', page: 'root' })
      return
    }
    talk.send(text, inChat, { startedAt, screen })
  }

  return {
    talk,
    /** The reply the agent is giving now in the chat, if it is giving one there. */
    getLive: (chatId: string) => {
      const live = talk.live.value
      return live?.chatId === chatId ? live.turn : null
    },
    send: (text: string): void => runInBackground(sendTo(text), reportFailure),
    /**
     * Opens the chat on the page in place of the card once the open note is left. The chat keeps what was on the screen,
     * which over the list of chats is nothing.
     */
    list,
    openChat: navigation.openChat,
    openTarget: navigation.openTarget,
    newChat: navigation.newChat,
    follow: navigation.follow,
  }
}

function useChatUpdates(
  options: AgentTalkOptions,
  archive: NonNullable<ReturnType<typeof useChats>['archive']>,
  history: ChatHistoryApi,
) {
  useChatSubscription(history, archive, options.timer)
  watch(archive.catalogue.error, (failure) => {
    if (failure && options.stack.top.value?.kind === 'chat') options.onError(failure.message)
  })
  watch(
    () => options.stack.top.value?.kind,
    (kind, previous) => {
      if (previous === 'chat' && kind !== 'chat')
        runInBackground(archive.catalogue.load(), reportFailure)
    },
  )
}

function createChatNavigation(
  options: Pick<AgentTalkOptions, 'stack' | 'getScreen' | 'leaveNote' | 'onError' | 'openFile'>,
  talk: ReturnType<typeof useChats>,
) {
  const { archive } = talk
  if (archive) {
    watch(options.stack.top, (page) => {
      if (page?.kind !== 'chat' || talk.chats.value.some((chat) => chat.id === page.id)) return
      const target = page.target ?? { chatId: page.id }
      runInBackground(
        archive
          .readTarget(target, () => options.stack.top.value === page)
          .then((result) => {
            if (!result.ok && options.stack.top.value === page) options.onError(result.error)
          }),
        reportFailure,
      )
    })
  }
  const opener = createChatLinkOpener({
    stack: options.stack,
    getScreen: options.getScreen,
    leaveNote: options.leaveNote,
    onError: options.onError,
    openFile: options.openFile,
    onOpen: (chatId) => {
      talk.dismiss()
      talk.remember(chatId)
    },
    read: (target, isCurrent) => {
      const local = talk.chats.value.find((chat) => chat.id === target.chatId)
      if (
        local &&
        !target.messageId &&
        (!archive || local.turns.length === 0 || talk.live.value?.chatId === target.chatId)
      ) {
        return Promise.resolve(asValue(undefined))
      }
      return (
        archive?.readTarget(target, isCurrent) ??
        Promise.resolve(asFailure(CHAT_WORDS.chatUnavailable))
      )
    },
  })

  const openTarget = (target: ChatTarget) => runInBackground(opener.open(target), reportFailure)
  function newChat(): void {
    const id = crypto.randomUUID()
    const chat = { id, title: CHAT_WORDS.newChat, turns: [], when: '' }
    if (archive) archive.append(chat)
    else talk.chats.value = [chat, ...talk.chats.value]
    openTarget({ kind: 'chat', chatId: id })
  }

  return {
    openTarget,
    newChat,
    openChat: (chatId: string): void => openTarget({ kind: 'chat', chatId }),
    follow: (href: string, files: readonly VaultFile[]) =>
      runInBackground(opener.follow(href, files), reportFailure),
  }
}
