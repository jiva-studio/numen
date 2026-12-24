import type { chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import { shallowRef, type Ref } from 'vue'
import type { Chat, ChatTurn } from '../lib/chat'
import { WORDS } from '../words'

type History = chathistory.ChatHistoryApi
type Query = Omit<chathistory.ChatQuery, 'cursor'>
type Page = chathistory.ChatPage
type OpenPage = chathistory.MessagePage

const defaultQuery: Query = { sort: 'lastMessageAt', order: 'desc' }
const date = new Intl.DateTimeFormat('en-GB', { dateStyle: 'medium', timeStyle: 'short' })

function readTurn(message: chathistory.SavedMessage, previous: readonly ChatTurn[]): ChatTurn {
  const local = previous.find((turn) => turn.messageId === message.messageId)
  const text = message.text || message.error || (message.isInterrupted ? WORDS.chatInterrupted : '')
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
    when: date.format(Date.parse(lastMessageAt)),
    turns: page.messages.map((message) => readTurn(message, turns)),
  }
}

/** A list request reads only summaries. A transcript is fetched for the selected chat. */
export function useChatArchive(history: History, chats: Ref<readonly Chat[]>) {
  const page = shallowRef<Page | null>(null)
  const opened = shallowRef<OpenPage | null>(null)
  const error = shallowRef<chathistory.HistoryError | null>(null)
  let query = defaultQuery
  let listRequest = 0
  let openRequest = 0

  async function load(next: Query = query): Promise<void> {
    if (next.sort !== query.sort || next.order !== query.order) page.value = null
    query = next
    const request = ++listRequest
    const result = await history.listChats(query)
    if (request !== listRequest) return
    error.value = result.ok ? null : result.error
    if (!result.ok) return
    page.value = result.value
    const summaries = new Map(result.value.chats.map((summary) => [summary.chatId, summary]))
    chats.value = chats.value.map((chat) => {
      const summary = summaries.get(chat.id)
      if (!summary) return chat
      return { ...chat, title: summary.title, when: date.format(Date.parse(summary.lastMessageAt)) }
    })
  }

  async function loadMore(): Promise<void> {
    const previous = page.value
    if (!previous?.nextCursor) return
    const request = ++listRequest
    const result = await history.listChats({ ...query, cursor: previous.nextCursor })
    if (request !== listRequest) return
    if (!result.ok) {
      if (result.error.code === 'failed_precondition') return load()
      error.value = result.error
      return
    }
    if (previous.revision !== result.value.revision) return load()
    error.value = null
    page.value = { ...result.value, chats: [...previous.chats, ...result.value.chats] }
  }

  async function open(selection: chathistory.MessageQuery): Promise<Result<Chat, string>> {
    const request = ++openRequest
    const previous = chats.value.find((chat) => chat.id === selection.chatId)
    const result = await history.getMessages(selection)
    if (request !== openRequest) return asFailure(WORDS.chatSelectionChanged)
    if (!result.ok) return asFailure(result.error.message)
    const current = chats.value.find((chat) => chat.id === selection.chatId)
    if (previous?.turns !== current?.turns) return asFailure(WORDS.chatSelectionChanged)
    const chat = readChat(result.value, chats.value)
    opened.value = result.value
    chats.value = [chat, ...chats.value.filter((other) => other.id !== chat.id)]
    return asValue(chat)
  }

  return { page, opened, error, load, loadMore, open }
}
