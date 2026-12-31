import { chathistory } from '@numen/plugin-sdk/contracts'
import { shallowRef, type Ref } from 'vue'
import type { Chat } from '../lib/chat'
import { formatChatDate } from '../lib/chatList'

type Query = Omit<chathistory.ChatQuery, 'cursor'>
const query: Query = { sort: 'lastMessageAt', order: 'desc' }

export function useChatCatalogue(
  history: chathistory.ChatHistoryApi,
  chats: Ref<readonly Chat[]>,
  onDelete: (chatId: string) => void,
) {
  const page = shallowRef<chathistory.ChatPage | null>(null)
  const error = shallowRef<chathistory.HistoryError | null>(null)
  let listRequest = 0

  async function change(chatId: string, title?: string): Promise<boolean> {
    const result =
      title === undefined
        ? await history.deleteChat(chatId)
        : await history.renameChat(chatId, title)
    if (!result.ok) return false
    if (title === undefined) {
      chats.value = chats.value.filter((chat) => chat.id !== chatId)
      onDelete(chatId)
    }
    await load()
    return true
  }

  async function load(): Promise<void> {
    const request = ++listRequest
    const result = await chathistory.readChats(history, query, page.value?.chats.length ?? 0)
    if (request !== listRequest) return
    error.value = result.ok ? null : result.error
    if (!result.ok) return
    page.value = result.value
    const summaries = new Map(result.value.chats.map((summary) => [summary.chatId, summary]))
    chats.value = chats.value.map((chat) => {
      const summary = summaries.get(chat.id)
      if (!summary) return chat
      return { ...chat, title: summary.title, when: formatChatDate(summary.lastMessageAt) }
    })
  }

  async function loadMore(): Promise<void> {
    const previous = page.value
    if (!previous?.nextCursor) return
    const request = ++listRequest
    const result = await history.listChats({ ...query, cursor: previous.nextCursor })
    if (request !== listRequest) return
    if (!result.ok) {
      error.value = result.error
      return
    }
    error.value = null
    page.value = chathistory.appendChats(previous, result.value)
    // A change since the loaded pages were read reaches them only by reading them again.
    if (previous.revision !== result.value.revision) return load()
  }

  return {
    page,
    error,
    load,
    loadMore,
    rename: (chatId: string, title: string) => change(chatId, title),
    deleteChat: (chatId: string) => change(chatId),
  }
}
