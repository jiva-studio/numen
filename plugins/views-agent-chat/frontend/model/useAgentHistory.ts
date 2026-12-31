import { ref } from 'vue'
import { asFailure, asValue, NOT_SERVED } from '@numen/plugin-sdk'
import { chathistory } from '@numen/plugin-sdk/contracts'
import { reserveChatRun, type Conversation } from '../thread'
import type { AgentTabDeps } from '../types'
import type { SavedConversation } from '../lib/saved'
import type { ChatOpening } from '../lib/chatTarget'
import type { AgentChoice } from './agents'
import { createDeletionStop } from './createDeletionStop'
import { useChatCatalogue } from './useChatCatalogue'
import { useHistoryPage } from './useHistoryPage'
import { t } from '../lib/t'

type History = NonNullable<AgentTabDeps['history']>
type Page = ReturnType<typeof useHistoryPage>
type State = Page['state']

function getHistoryError() {
  return {
    code: 'unavailable',
    get message() {
      return t('chat.unavailable')
    },
  }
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
  let isUnsaved = false

  async function restore(saved: SavedConversation, opening?: ChatOpening) {
    catalogue.open().catch(() => {
      catalogue.error.value = getHistoryError()
    })
    if (opening) return page.show(opening)
    if (!saved.isArchived) return
    state.isArchived.value = true
    await page.refresh()
    // No plugin keeps the history, so the tab starts a new dialogue.
    if (state.error.value?.code !== NOT_SERVED) return
    state.error.value = undefined
    state.isArchived.value = false
  }

  function getRefusal(): chathistory.HistoryError | undefined {
    if (state.isLoading.value || page.isClosed()) {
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
    shown: ref(0),
    restore,
    reserve,
    show: page.show,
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
