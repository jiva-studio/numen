import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Conversation } from '../thread'
import type { MessageFocus, Turn } from '../types'
import { getChatOpening, type ChatOpening } from '../lib/chatTarget'
import type { useChatCatalogue } from './useChatCatalogue'
import { t } from '../lib/t'

type Page = chathistory.MessagePage
type Catalogue = ReturnType<typeof useChatCatalogue>
const PAGE_SIZE = 20
const MAX_PAGES = 3

function readTurns(messages: readonly chathistory.SavedMessage[]): Turn[] {
  const completed = new Set(
    messages
      .filter((message) => message.role === 'assistant' && message.status === 'completed')
      .map((message) => message.parentId),
  )
  return messages.map((message) =>
    message.role === 'user' && !completed.has(message.messageId)
      ? { ...readTurn(message), isUnanswered: true }
      : readTurn(message),
  )
}

function readTurn(message: chathistory.SavedMessage): Turn {
  const voice = message.role === 'user' ? 'prompt' : 'response'
  const failed =
    message.status === 'failed' || message.status === 'interrupted' || message.isInterrupted
  return {
    id: message.messageId,
    voice,
    get text() {
      return message.text || message.error || (failed ? t('chat.stopped') : '')
    },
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
  watch([catalogue.rows, conversation.isAnswerPending], ([rows]) => {
    const latest = rows.find((row) => row.chatId === state.chatId.value)
    if (!latest) return
    state.title.value = latest.title
    const page = state.page.value
    if (!page || latest.sourceRevision === page.chat.sourceRevision) return
    if (conversation.isAnswerPending.value || state.isLoading.value) return
    if (state.focus.value || page.hasLater) return
    refresh().catch(() => {
      state.error.value = {
        code: 'unavailable',
        get message() {
          return t('chat.unavailable')
        },
      }
    })
  })
}

function applyOpening(state: State, conversation: Conversation, opening: ChatOpening) {
  const { page } = opening
  state.isLoading.value = false
  state.error.value = undefined
  state.isArchived.value = true
  state.page.value = page
  state.title.value = page.chat.title
  state.focus.value = opening.focus
  if (!page.hasLater) state.parentId.value = page.messages.at(-1)?.messageId ?? ''
  conversation.turns.value = readTurns(page.messages)
}

function getTarget(opening: ChatOpening) {
  const { page, focus } = opening
  const chatId = page.chat.chatId
  if (!focus) return { chatId }
  const { messageId, span } = focus
  if (!span) return { chatId, messageId }
  return { chatId, messageId, match: { revision: page.chat.sourceRevision, span } }
}

function useDeferredOpening(
  pending: Conversation['isAnswerPending'],
  show: (opening: ChatOpening) => void,
  read: (query: chathistory.MessageQuery) => Promise<Page | undefined>,
) {
  const deferred = shallowRef<ChatOpening>()
  watch([pending, deferred], async ([isPending, opening]) => {
    if (isPending || !opening) return
    show(opening)
    if (!opening.page.messages.some((message) => message.status === 'pending')) return
    const target = getTarget(opening)
    const page = await read({
      chatId: target.chatId,
      ...(target.messageId ? { messageId: target.messageId } : {}),
    })
    const updated = page && getChatOpening(page, target)
    if (updated) show(updated)
  })
  return deferred
}

export function useHistoryPage(
  api: chathistory.ChatHistoryApi,
  chatId: string,
  conversation: Conversation,
  catalogue: Catalogue,
) {
  const state = usePageState(chatId)
  let request = 0
  let isClosed = false
  let pages: readonly Page[] = []
  const deferred = useDeferredOpening(conversation.isAnswerPending, show, read)

  function show(
    opening: ChatOpening,
    isResuming = false,
    loaded: readonly Page[] = [opening.page],
  ) {
    if (isClosed || opening.page.chat.chatId !== state.chatId.value) return
    request++
    if (!isResuming && conversation.isAnswerPending.value) {
      state.isLoading.value = false
      deferred.value = opening
      return
    }
    deferred.value = undefined
    pages = loaded
    applyOpening(state, conversation, opening)
  }

  async function read(query: chathistory.MessageQuery) {
    const own = ++request
    state.isLoading.value = true
    const result = await api.getMessages({ ...query, limit: PAGE_SIZE })
    if (own !== request) return undefined
    state.isLoading.value = false
    if (result.ok) return result.value
    state.error.value = result.error
    return undefined
  }

  async function refresh(isResuming = false) {
    const page = await read({ chatId: state.chatId.value })
    if (page) show({ page }, isResuming)
  }

  async function loadAdjacent(earlier: boolean) {
    const previous = state.page.value
    if (!previous || state.isLoading.value || conversation.isAnswerPending.value) return
    const query = getAdjacentQuery(previous, earlier)
    if (!query) return
    const next = await read(query)
    if (!next) return
    if (next.chat.sourceRevision !== previous.chat.sourceRevision) return refresh()
    join(previous, next, earlier)
  }

  function join(previous: Page, next: Page, earlier: boolean) {
    const joined = joinPages(previous, next, pages, earlier)
    if (!joined) return
    const { page, retained } = joined
    const focus = state.focus.value
    const keepFocus =
      focus && page.messages.some((message) => message.messageId === focus.messageId)
    show({ page, ...(keepFocus ? { focus } : {}) }, false, retained)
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
      canLoadEarlier: computed(() => state.page.value?.hasEarlier ?? false),
      canLoadLater: computed(() => state.page.value?.hasLater ?? false),
      loadEarlier: () => loadAdjacent(true),
      loadLater: () => loadAdjacent(false),
    },
  }
}

function joinPages(previous: Page, next: Page, pages: readonly Page[], earlier: boolean) {
  const existing = new Set(previous.messages.map((message) => message.messageId))
  if (next.messages.some((message) => existing.has(message.messageId))) return
  const expanded = earlier ? [next, ...pages] : [...pages, next]
  const retained = earlier ? expanded.slice(0, MAX_PAGES) : expanded.slice(-MAX_PAGES)
  const dropped = expanded.length > MAX_PAGES
  const page = {
    ...next,
    messages: retained.flatMap((item) => item.messages),
    hasEarlier: earlier ? next.hasEarlier : previous.hasEarlier || dropped,
    hasLater: earlier ? previous.hasLater || dropped : next.hasLater,
  }
  return { page, retained }
}
