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

function readSelectedPage(
  result: Result<OpenPage, chathistory.HistoryError>,
  messageId?: string,
): Result<OpenPage, string> {
  if (!result.ok)
    return asFailure(result.error.code === 'not_found' ? WORDS.chatUnavailable : result.error.message)
  if (messageId && !result.value.messages.some((message) => message.messageId === messageId))
    return asFailure(WORDS.chatUnavailable)
  return result
}

function getAdjacentQuery(page: OpenPage, side: 'earlier' | 'later') {
  const { chatId } = page.chat
  if (side === 'earlier') {
    const first = page.messages.at(0)
    return first && page.hasEarlier ? { chatId, beforeId: first.messageId } : undefined
  }
  const last = page.messages.at(-1)
  return last && page.hasLater ? { chatId, afterId: last.messageId } : undefined
}

function joinPages(current: OpenPage, adjacent: OpenPage, before: boolean): OpenPage {
  return {
    ...current,
    hasEarlier: before ? adjacent.hasEarlier : current.hasEarlier,
    hasLater: before ? current.hasLater : adjacent.hasLater,
    messages: before
      ? [...adjacent.messages, ...current.messages]
      : [...current.messages, ...adjacent.messages],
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
    const page = readSelectedPage(result, selection.messageId)
    if (!page.ok) return page
    const current = chats.value.find((chat) => chat.id === selection.chatId)
    if (previous?.turns !== current?.turns) return asFailure(WORDS.chatSelectionChanged)
    const chat = readChat(page.value, chats.value)
    opened.value = page.value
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
    const query = getAdjacentQuery(current, side)
    if (!query) return
    const { chatId } = query
    const request = openRequest
    const chat = chats.value.find((one) => one.id === chatId)
    if (!chat) return
    const result = await history.getMessages(query)
    if (request !== openRequest || current !== opened.value) return
    if (chats.value.find((one) => one.id === chatId)?.turns !== chat.turns) return
    if (!result.ok) {
      catalogue.error.value = result.error
      return
    }
    const adjacent = result.value
    const before = side === 'earlier'
    opened.value = joinPages(current, adjacent, before)
    const added = readChat(adjacent, chats.value)
    const turns = before ? [...added.turns, ...chat.turns] : [...chat.turns, ...added.turns]
    chats.value = chats.value.map((one) =>
      one.id === chatId ? { ...one, turns } : one,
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
