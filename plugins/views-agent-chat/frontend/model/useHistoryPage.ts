import { onScopeDispose, ref, shallowRef, watch } from 'vue'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Conversation } from '../thread'
import type { MessageFocus, Turn } from '../types'
import type { ChatOpening } from '../lib/chatTarget'
import type { useChatCatalogue } from './useChatCatalogue'
import { WORDS } from '../words'

type Page = chathistory.MessagePage
type Catalogue = ReturnType<typeof useChatCatalogue>

function readTurn(message: chathistory.SavedMessage): Turn {
  const voice = message.role === 'user' ? 'prompt' : 'response'
  const failed =
    message.status === 'failed' || message.status === 'interrupted' || message.isInterrupted
  return {
    id: message.messageId,
    voice,
    text: message.text || message.error,
    state: failed ? 'failed' : 'settled',
    ...(message.error && message.text ? { aside: message.error } : {}),
  }
}

function getAdjacentQuery(page: Page, earlier: boolean): chathistory.MessageQuery | undefined {
  const { chatId } = page.chat
  if (earlier) {
    const first = page.messages[0]
    if (first && page.hasEarlier) return { chatId, beforeId: first.messageId }
    return undefined
  }
  const last = page.messages.at(-1)
  if (last && page.hasLater) return { chatId, afterId: last.messageId }
  return undefined
}

function joinPages(previous: Page, next: Page, earlier: boolean): Page {
  const first = earlier ? next : previous
  const last = earlier ? previous : next
  return {
    ...next,
    messages: [...first.messages, ...last.messages],
    hasEarlier: first.hasEarlier,
    hasLater: last.hasLater,
  }
}

function usePageState(chatId: string) {
  return {
    chatId: ref(chatId),
    title: ref(''),
    focus: shallowRef<MessageFocus>(),
    error: shallowRef<chathistory.HistoryError>(),
    isLoading: ref(false),
    isArchived: ref(false),
    page: shallowRef<Page>(),
    parentId: ref(''),
  }
}

type State = ReturnType<typeof usePageState>

function watchCatalogue(
  catalogue: Catalogue,
  state: State,
  conversation: Conversation,
  refresh: () => Promise<void>,
) {
  watch(catalogue.rows, (rows) => {
    const latest = rows.find((row) => row.chatId === state.chatId.value)
    if (!latest) return
    state.title.value = latest.title
    const page = state.page.value
    if (!page || latest.sourceRevision === page.chat.sourceRevision) return
    if (conversation.isAnswerPending.value || state.isLoading.value) return
    if (state.focus.value || page.hasLater) return
    refresh().catch(() => {
      state.error.value = { code: 'unavailable', message: WORDS.chatUnavailable }
    })
  })
}

export function useHistoryPage(
  api: chathistory.ChatHistoryApi,
  chatId: string,
  conversation: Conversation,
  catalogue: Catalogue,
) {
  const state = usePageState(chatId)
  const canLoadEarlier = ref(false)
  const canLoadLater = ref(false)
  let request = 0
  let isClosed = false

  function show(opening: ChatOpening) {
    if (isClosed || opening.page.chat.chatId !== state.chatId.value) return
    request++
    const { page } = opening
    state.isLoading.value = false
    state.error.value = undefined
    state.isArchived.value = true
    state.page.value = page
    state.title.value = page.chat.title
    canLoadEarlier.value = page.hasEarlier
    canLoadLater.value = page.hasLater
    state.focus.value = opening.focus
    if (!page.hasLater) state.parentId.value = page.messages.at(-1)?.messageId ?? ''
    if (!conversation.isAnswerPending.value) conversation.turns.value = page.messages.map(readTurn)
  }

  async function read(query: chathistory.MessageQuery) {
    const own = ++request
    state.isLoading.value = true
    const result = await api.getMessages(query)
    if (own !== request) return undefined
    state.isLoading.value = false
    if (result.ok) return result.value
    state.error.value = result.error
    return undefined
  }

  async function refresh() {
    const page = await read({ chatId: state.chatId.value })
    if (page) show({ page })
  }

  async function loadAdjacent(earlier: boolean) {
    const previous = state.page.value
    if (!previous || state.isLoading.value || conversation.isAnswerPending.value) return
    const query = getAdjacentQuery(previous, earlier)
    if (!query) return
    const next = await read(query)
    if (!next) return
    if (next.chat.sourceRevision !== previous.chat.sourceRevision) return refresh()
    show({ page: joinPages(previous, next, earlier) })
  }

  watchCatalogue(catalogue, state, conversation, refresh)
  onScopeDispose(() => {
    request++
    isClosed = true
  })

  return {
    state,
    show,
    refresh,
    isClosed: () => isClosed,
    pagination: {
      canLoadEarlier,
      canLoadLater,
      loadEarlier: () => loadAdjacent(true),
      loadLater: () => loadAdjacent(false),
    },
  }
}
