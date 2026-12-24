import { asFailure } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { reserveChatRun, type Conversation } from '../thread'
import type { AgentTabDeps } from '../types'
import type { SavedConversation } from '../lib/saved'
import type { ChatOpening } from '../lib/chatTarget'
import type { AgentChoice } from './agents'
import { getLegacyId, importSavedChat } from './importSavedChat'
import { useChatCatalogue } from './useChatCatalogue'
import { useHistoryPage } from './useHistoryPage'
import { WORDS } from '../words'

type History = NonNullable<AgentTabDeps['history']>
type Page = ReturnType<typeof useHistoryPage>
type State = Page['state']

function getUnavailable() {
  return { code: 'unavailable', message: WORDS.chatUnavailable }
}

async function restoreLegacy(api: History['api'], page: Page, saved: SavedConversation, tabId: string) {
  try {
    if (!saved.chatId) page.state.chatId.value = await getLegacyId(tabId, 'chat')
    if (!page.isClosed()) return await importSavedChat(api, page.state.chatId.value, saved)
  } catch {
    return asFailure(getUnavailable())
  }
  return asFailure(getUnavailable())
}

function canResume(page: Page) {
  const { state } = page
  if (!state.isArchived.value) return true
  return !page.pagination.canLoadLater.value && !state.error.value &&
    state.page.value?.messages.at(-1)?.messageId === state.parentId.value
}

async function finishInterrupted(api: History['api'], state: State) {
  const last = state.page.value?.messages.at(-1)
  if (!last?.isInterrupted || last.status !== 'pending') return undefined
  return api.turns.finishTurn({
    chatId: state.chatId.value,
    runId: last.runId,
    sequence: last.sequence + 1,
    status: 'interrupted',
    text: '',
  })
}

function getTurnStart(state: State, agents: AgentChoice | null, text: string): chathistory.TurnStart {
  return {
    chatId: state.chatId.value,
    runId: crypto.randomUUID(),
    questionId: crypto.randomUUID(),
    answerId: crypto.randomUUID(),
    parentId: state.parentId.value,
    text,
    agent: agents?.selected.agentId.value ?? '',
    model: agents?.selected.modelId.value ?? '',
  }
}

async function reserveTurn(api: History['api'], page: Page, agents: AgentChoice | null, text: string) {
  const { state } = page
  if (!canResume(page)) {
    await page.refresh()
    if (state.error.value || page.pagination.canLoadLater.value || page.isClosed()) {
      return asFailure(state.error.value ?? getUnavailable())
    }
  }
  const interrupted = await finishInterrupted(api, state)
  if (interrupted && !interrupted.ok) return interrupted
  const result = await reserveChatRun(api.turns, getTurnStart(state, agents, text))
  if (!result.ok) {
    if (result.error.code === 'failed_precondition' || result.error.code === 'already_started') {
      await page.refresh()
    } else state.error.value = result.error
    return result
  }
  state.isArchived.value = true
  state.error.value = undefined
  state.parentId.value = result.value.answerId
  state.focus.value = undefined
  return result
}

function createHistorySession(
  api: History['api'],
  page: Page,
  agents: AgentChoice | null,
  catalogue: ReturnType<typeof useChatCatalogue>,
) {
  const { state } = page
  let legacy: SavedConversation | undefined

  async function restore(saved: SavedConversation, tabId: string, opening?: ChatOpening) {
    catalogue.open().catch(() => {
      catalogue.error.value = getUnavailable()
    })
    if (opening) return page.show(opening)
    if (saved.turns.length && !saved.isArchived) {
      legacy = saved
      state.isLoading.value = true
      const result = await restoreLegacy(api, page, saved, tabId)
      if (page.isClosed()) return
      if (!result.ok) {
        state.error.value = result.error
        state.isLoading.value = false
        return
      }
      legacy = undefined
    } else if (!saved.isArchived) return
    state.isArchived.value = true
    await page.refresh()
  }

  async function reserve(text: string) {
    if (state.isLoading.value || legacy || page.isClosed()) {
      return asFailure(state.error.value ?? getUnavailable())
    }
    if (state.isArchived.value && !state.page.value && state.error.value) {
      return asFailure(state.error.value)
    }
    return reserveTurn(api, page, agents, text)
  }

  return { isArchived: state.isArchived, restore, reserve, show: page.show, getLegacy: () => legacy }
}

export function useAgentHistory(
  history: History,
  conversation: Conversation,
  agents: AgentChoice | null,
) {
  const { api } = history
  const catalogue = useChatCatalogue(api)
  const page = useHistoryPage(api, history.chatId, conversation, catalogue)
  const { chatId, title, focus, error } = page.state
  return {
    chatId,
    title,
    focus,
    error,
    catalogue,
    pagination: page.pagination,
    session: createHistorySession(api, page, agents, catalogue),
    actions: {
      start: history.start,
      open: history.open,
      search: (query: string) => api.searchChats({ query }),
      rename: api.renameChat,
      remove: api.deleteChat,
    },
  }
}
