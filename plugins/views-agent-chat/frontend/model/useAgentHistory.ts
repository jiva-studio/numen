import { onScopeDispose, ref, shallowRef, watch } from 'vue'
import { asFailure } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Conversation } from '../thread'
import { reserveChatRun } from '../thread/model/chatRun'
import type { AgentTabDeps, MessageFocus, Turn } from '../types'
import type { SavedConversation } from '../lib/saved'
import type { ChatOpening } from '../lib/chatTarget'
import type { AgentChoice } from './agents'
import { getLegacyId, importSavedChat } from './importSavedChat'
import { useChatCatalogue } from './useChatCatalogue'
import { WORDS } from '../words'

type History = NonNullable<AgentTabDeps['history']>
type Page = chathistory.MessagePage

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

export function useAgentHistory(
  history: History,
  conversation: Conversation,
  agents: AgentChoice | null,
) {
  const { api } = history
  const chatId = ref(history.chatId)
  const title = ref('')
  const focus = shallowRef<MessageFocus>()
  const error = shallowRef<chathistory.HistoryError>()
  const isLoading = ref(false)
  const isArchived = ref(false)
  const canLoadEarlier = ref(false)
  const canLoadLater = ref(false)
  const catalogue = useChatCatalogue(api)
  let page: Page | undefined
  let request = 0
  let isClosed = false
  let legacy: SavedConversation | undefined
  let parentId = ''

  function show(opening: ChatOpening) {
    if (isClosed || opening.page.chat.chatId !== chatId.value) return
    request++
    isLoading.value = false
    error.value = undefined
    isArchived.value = true
    page = opening.page
    title.value = page.chat.title
    canLoadEarlier.value = page.hasEarlier
    canLoadLater.value = page.hasLater
    focus.value = opening.focus
    if (!page.hasLater) parentId = page.messages.at(-1)?.messageId ?? ''
    if (!conversation.isAnswerPending.value) conversation.turns.value = page.messages.map(readTurn)
  }

  async function refresh() {
    const own = ++request
    isLoading.value = true
    const result = await api.getMessages({ chatId: chatId.value })
    if (own !== request) return
    isLoading.value = false
    if (result.ok) show({ page: result.value })
    else error.value = result.error
  }

  async function restore(saved: SavedConversation, tabId: string, opening?: ChatOpening) {
    void catalogue.open()
    if (opening) return show(opening)
    if (saved.turns.length && !saved.isArchived) {
      legacy = saved
      isLoading.value = true
      const result = await restoreLegacy(saved, tabId)
      if (isClosed) return
      if (!result.ok) {
        error.value = result.error
        isLoading.value = false
        return
      }
      legacy = undefined
    } else if (!saved.isArchived) return
    isArchived.value = true
    await refresh()
  }

  async function restoreLegacy(saved: SavedConversation, tabId: string) {
    try {
      if (!saved.chatId) chatId.value = await getLegacyId(tabId, 'chat')
      if (!isClosed) return await importSavedChat(api, chatId.value, saved)
    } catch {
      return asFailure({ code: 'unavailable', message: WORDS.chatUnavailable })
    }
    return asFailure({ code: 'unavailable', message: WORDS.chatUnavailable })
  }

  async function loadAdjacent(earlier: boolean) {
    const previous = page
    if (!previous || isLoading.value || conversation.isAnswerPending.value) return
    const boundary = earlier ? previous.messages[0] : previous.messages.at(-1)
    if (!boundary || !(earlier ? previous.hasEarlier : previous.hasLater)) return
    const own = ++request
    isLoading.value = true
    const result = await api.getMessages(
      earlier
        ? { chatId: chatId.value, beforeId: boundary.messageId }
        : { chatId: chatId.value, afterId: boundary.messageId },
    )
    if (own !== request) return
    isLoading.value = false
    if (!result.ok) {
      error.value = result.error
      return
    }
    const next = result.value
    if (next.chat.sourceRevision !== previous.chat.sourceRevision) return refresh()
    show({
      page: {
        ...next,
        messages: earlier
          ? [...next.messages, ...previous.messages]
          : [...previous.messages, ...next.messages],
        hasEarlier: earlier ? next.hasEarlier : previous.hasEarlier,
        hasLater: earlier ? previous.hasLater : next.hasLater,
      },
    })
  }

  async function reserve(text: string) {
    if (isLoading.value || legacy || isClosed || (isArchived.value && !page && error.value)) {
      return asFailure(error.value ?? { code: 'unavailable', message: WORDS.chatUnavailable })
    }
    if (
      isArchived.value &&
      (canLoadLater.value || page?.messages.at(-1)?.messageId !== parentId || error.value)
    ) {
      await refresh()
      if (error.value || canLoadLater.value)
        return asFailure(
          error.value ?? {
            code: 'unavailable',
            message: WORDS.chatUnavailable,
          },
        )
    }
    const last = page?.messages.at(-1)
    if (last?.isInterrupted && last.status === 'pending') {
      const result = await api.turns.finishTurn({
        chatId: chatId.value,
        runId: last.runId,
        sequence: last.sequence + 1,
        status: 'interrupted',
        text: '',
      })
      if (!result.ok) return result
    }
    const result = await reserveChatRun(api.turns, {
      chatId: chatId.value,
      runId: crypto.randomUUID(),
      questionId: crypto.randomUUID(),
      answerId: crypto.randomUUID(),
      parentId,
      text,
      agent: agents?.selected.agentId.value ?? '',
      model: agents?.selected.modelId.value ?? '',
    })
    if (!result.ok) {
      if (result.error.code === 'failed_precondition' || result.error.code === 'already_started')
        await refresh()
      else error.value = result.error
      return result
    }
    isArchived.value = true
    error.value = undefined
    parentId = result.value.answerId
    focus.value = undefined
    return result
  }

  async function rename(value: string) {
    const result = await api.renameChat(chatId.value, value)
    if (result.ok) title.value = value
    else error.value = result.error
  }

  async function remove() {
    const result = await api.deleteChat(chatId.value)
    if (result.ok) history.close()
    else error.value = result.error
  }

  watch(catalogue.rows, (rows) => {
    const latest = rows.find((row) => row.chatId === chatId.value)
    if (latest) title.value = latest.title
    if (
      latest &&
      page &&
      latest.sourceRevision !== page.chat.sourceRevision &&
      !conversation.isAnswerPending.value &&
      !isLoading.value &&
      !focus.value &&
      !canLoadLater.value
    )
      void refresh()
  })
  onScopeDispose(() => {
    request++
    isClosed = true
  })

  return {
    chatId,
    title,
    focus,
    error,
    isArchived,
    catalogue,
    actions: { start: history.start, rename, remove },
    pagination: {
      canLoadEarlier,
      canLoadLater,
      loadEarlier: () => loadAdjacent(true),
      loadLater: () => loadAdjacent(false),
    },
    open: history.open,
    reserve,
    restore,
    show,
    search: (query: string) => api.searchChats({ query }),
    getLegacy: () => legacy,
  }
}
