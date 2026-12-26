import { asFailure, asValue, NOT_SERVED } from '@numen/plugin-sdk'
import { chathistory } from '@numen/plugin-sdk/contracts'
import { reserveChatRun, type Conversation } from '../thread'
import type { AgentTabDeps } from '../types'
import type { SavedConversation } from '../lib/saved'
import type { ChatOpening } from '../lib/chatTarget'
import type { AgentChoice } from './agents'
import { getLegacyId, importSavedChat } from './importSavedChat'
import { createDeletionStop } from './createDeletionStop'
import { useChatCatalogue } from './useChatCatalogue'
import { useHistoryPage } from './useHistoryPage'
import { WORDS } from '../words'

type History = NonNullable<AgentTabDeps['history']>
type Page = ReturnType<typeof useHistoryPage>
type State = Page['state']

function getHistoryError() {
  return { code: 'unavailable', message: WORDS.chatUnavailable }
}

async function restoreLegacy(
  api: History['api'],
  page: Page,
  saved: SavedConversation,
  tabId: string,
) {
  try {
    if (!saved.chatId) page.state.chatId.value = await getLegacyId(tabId, 'chat')
    if (!page.isClosed()) return await importSavedChat(api, page.state.chatId.value, saved)
  } catch {
    return asFailure(getHistoryError())
  }
  return asFailure(getHistoryError())
}

function canResume(page: Page) {
  const { state } = page
  if (!state.isArchived.value) return true
  return (
    !page.pagination.canLoadLater.value &&
    !state.error.value &&
    state.page.value?.messages.at(-1)?.messageId === state.parentId.value
  )
}

async function finishInterrupted(api: Pick<History['api'], 'turns'>, state: State) {
  const last = state.page.value?.messages.at(-1)
  if (!last?.isInterrupted || last.status !== 'pending') return undefined
  return api.turns.finishTurn({
    chatId: state.chatId.value,
    runId: last.runId,
    sequence: 1,
    status: 'interrupted',
    text: '',
  })
}

function getTurnStart(
  state: State,
  agents: AgentChoice | null,
  text: string,
): chathistory.TurnStart {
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

async function reserveTurn(
  archive: Parameters<typeof reserveChatRun>[0],
  page: Page,
  agents: AgentChoice | null,
  text: string,
) {
  const { state } = page
  if (!canResume(page)) await page.refresh(true)
  if (page.isClosed() || !canResume(page)) return asFailure(state.error.value ?? getHistoryError())
  const interrupted = await finishInterrupted(archive, state)
  if (interrupted && !interrupted.ok) return interrupted
  const result = await reserveChatRun(archive, getTurnStart(state, agents, text))
  if (!result.ok) {
    if (result.error.code === NOT_SERVED) return result
    await recoverReservation(page, result.error)
    return result
  }
  state.isArchived.value = true
  state.error.value = undefined
  state.parentId.value = result.value.answerId
  state.focus.value = undefined
  return result
}

async function recoverReservation(page: Page, error: chathistory.HistoryError) {
  if (error.code === 'failed_precondition' || error.code === 'already_started') {
    await page.refresh(true)
  } else page.state.error.value = error
}

function createHistorySession(
  api: History['api'],
  page: Page,
  agents: AgentChoice | null,
  catalogue: ReturnType<typeof useChatCatalogue>,
) {
  const { state } = page
  const archive = { ...api, context: chathistory.createChatContext(api) }
  let legacy: SavedConversation | undefined
  let isUnsaved = false

  async function restore(saved: SavedConversation, tabId: string, opening?: ChatOpening) {
    catalogue.open().catch(() => {
      catalogue.error.value = getHistoryError()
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

  function getRefusal(): chathistory.HistoryError | undefined {
    if (state.isLoading.value || legacy || page.isClosed()) {
      return state.error.value ?? getHistoryError()
    }
    return state.isArchived.value && !state.page.value ? state.error.value : undefined
  }

  // Once Chat History is off, the turns of the open tab are the only copy: a chat stays unsaved until its tab closes.
  async function reserve(text: string) {
    if (isUnsaved) return asValue(undefined)
    const refusal = getRefusal()
    if (refusal) return asFailure(refusal)
    const result = await reserveTurn(archive, page, agents, text)
    if (result.ok || result.error.code !== NOT_SERVED || state.page.value?.hasLater) return result
    isUnsaved = true
    return asValue(undefined)
  }

  return {
    isArchived: state.isArchived,
    restore,
    reserve,
    show: page.show,
    getLegacy: () => legacy,
  }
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
  const session = createHistorySession(api, page, agents, catalogue)
  const stopOnDeletion = createDeletionStop(api, catalogue.rows, conversation)
  const guardedSession = { ...session, reserve: stopOnDeletion(session.reserve) }
  return {
    chatId,
    title,
    focus,
    error,
    catalogue,
    pagination: page.pagination,
    session: guardedSession,
    actions: {
      start: history.start,
      open: history.open,
      search: history.search,
      rename: api.renameChat,
      remove: api.deleteChat,
    },
  }
}
