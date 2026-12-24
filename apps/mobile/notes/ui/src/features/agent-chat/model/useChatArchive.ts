import type { chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import { shallowRef, type Ref } from 'vue'
import type { Chat, ChatTurn } from '../lib/chat'
import { WORDS } from '../words'
import { formatChatDate } from '../lib/chatList'
import { useChatCatalogue } from './useChatCatalogue'

type History = chathistory.ChatHistoryApi
type OpenPage = chathistory.MessagePage

function readTurn(message: chathistory.SavedMessage, previous: readonly ChatTurn[]): ChatTurn {
  const local = previous.find((turn) => turn.messageId === message.messageId)
  const text = [message.text, message.error].filter(Boolean).join('\n') ||
    (message.isInterrupted ? WORDS.chatInterrupted : '')
  const interruption = message.isInterrupted
    ? { runId: message.runId, sequence: message.sequence }
    : undefined
  return {
    ...(local?.run === message.runId ? local : {}),
    isMine: message.role === 'user',
    messageId: message.messageId,
    text,
    ...(interruption ? { interruption } : {}),
  }
}

function readChat(page: OpenPage, previous: readonly Chat[]): Chat {
  const { chatId, title, lastMessageAt } = page.chat
  const turns = previous.find((chat) => chat.id === chatId)?.turns ?? []
  return {
    id: chatId,
    title,
    when: formatChatDate(lastMessageAt),
    turns: page.messages.map((message) => readTurn(message, turns)),
  }
}

/** A list request reads only summaries. A transcript is fetched for the selected chat. */
export function useChatArchive(history: History, chats: Ref<readonly Chat[]>) {
  const opened = shallowRef<OpenPage | null>(null)
  let openRequest = 0
  const catalogue = useChatCatalogue(history, chats, (chatId) => {
    if (opened.value?.chat.chatId === chatId) opened.value = null
    openRequest++
  })

  async function open(
    selection: chathistory.MessageQuery,
    isCurrent: () => boolean = () => true,
  ): Promise<Result<Chat, string>> {
    const request = ++openRequest
    const previous = chats.value.find((chat) => chat.id === selection.chatId)
    const result = await history.getMessages(selection)
    if (request !== openRequest || !isCurrent()) return asFailure(WORDS.chatSelectionChanged)
    if (!result.ok && result.error.code === 'not_found') return asFailure(WORDS.chatUnavailable)
    if (!result.ok) return asFailure(result.error.message)
    if (
      selection.messageId &&
      !result.value.messages.some((message) => message.messageId === selection.messageId)
    ) return asFailure(WORDS.chatUnavailable)
    const current = chats.value.find((chat) => chat.id === selection.chatId)
    if (previous?.turns !== current?.turns) return asFailure(WORDS.chatSelectionChanged)
    const chat = readChat(result.value, chats.value)
    opened.value = result.value
    chats.value = [chat, ...chats.value.filter((other) => other.id !== chat.id)]
    return asValue(chat)
  }

  async function readTarget(
    target: { readonly chatId: string; readonly messageId?: string },
    isCurrent: () => boolean,
  ): Promise<Result<undefined, string>> {
    const selection = target.messageId
      ? { chatId: target.chatId, messageId: target.messageId }
      : { chatId: target.chatId }
    const result = await open(selection, isCurrent)
    return result.ok ? asValue(undefined) : result
  }

  async function loadAdjacent(side: 'earlier' | 'later'): Promise<void> {
    const current = opened.value
    if (!current) return
    const before = side === 'earlier'
    const anchor = before ? current.messages[0] : current.messages.at(-1)
    if (!anchor || !(before ? current.hasEarlier : current.hasLater)) return
    const chatId = current.chat.chatId
    const request = openRequest
    const chat = chats.value.find((one) => one.id === chatId)
    const result = await history.getMessages(
      before ? { chatId, beforeId: anchor.messageId } : { chatId, afterId: anchor.messageId },
    )
    if (request !== openRequest || current !== opened.value || !chat) return
    if (chats.value.find((one) => one.id === chatId)?.turns !== chat.turns) return
    if (!result.ok) {
      catalogue.error.value = result.error
      return
    }
    const adjacent = result.value
    const join = <T>(one: readonly T[], other: readonly T[]) =>
      before ? [...other, ...one] : [...one, ...other]
    opened.value = {
      ...current,
      hasEarlier: before ? adjacent.hasEarlier : current.hasEarlier,
      hasLater: before ? current.hasLater : adjacent.hasLater,
      messages: join(current.messages, adjacent.messages),
    }
    const added = readChat(adjacent, chats.value)
    chats.value = chats.value.map((one) =>
      one.id === chatId ? { ...one, turns: join(one.turns, added.turns) } : one,
    )
  }

  return {
    catalogue,
    opened,
    search: (query: string) => history.searchChats({ query }),
    open,
    readTarget,
    loadEarlier: () => loadAdjacent('earlier'),
    loadLater: () => loadAdjacent('later'),
  }
}
