/**
 * The agent tab kind: a conversation with the agent, a tab of it per conversation.
 *
 * A question sent to the window goes to the most recently focused tab, and the
 * window opens a tab when there is none. A command issued from a conversation
 * applies to the note the window currently tracks, since a conversation has no
 * note of its own.
 */
import { Bot } from '@lucide/vue'
import type { Component } from 'vue'
import type { TabKindRegistration } from '@numen/plugin-sdk'
import { chataddress } from '@numen/plugin-sdk/contracts'
import type { ChatOpening } from '../lib/chatTarget'
import { createChatNavigator } from './chatNavigator'
import { createTabTitle } from '../lib/title'
import { createSavedConversation, parseSavedConversation } from '../lib/saved'
import { createAgentTabDeps, type AgentChatHost } from './tabDeps'
import type { AgentTabState } from './useAgentConversation'
import type { AgentTabDeps, ChatTarget } from '../types'
import { WORDS as words } from '../words'

/** The word agent tabs are filed under. */
export const AGENT = 'agent'

const getAgentTitle = (state: AgentTabState): string =>
  createTabTitle(
    state.history?.title.value ||
      state.addresses.turns.value.find((turn) => turn.voice === 'prompt')?.text ||
      '',
  ) || words.agent

function getChatId(path: string): string | undefined {
  const address = chataddress.parse(path)
  return address.kind === 'chat' ? address.chatId : undefined
}

function createHistoryNavigation(host: AgentChatHost, states: Map<string, AgentTabState>) {
  const archive = host.history
  if (!archive) return undefined
  const openings = new Map<string, ChatOpening>()
  const navigator = createChatNavigator(archive.api, async (opening, isCurrent) => {
    const { chatId } = opening.page.chat
    openings.set(chatId, opening)
    try {
      const id = await archive.open(`numen://chat/${chatId}`)
      if (isCurrent() && id) states.get(id)?.history?.session.show(opening)
    } finally {
      if (openings.get(chatId) === opening) openings.delete(chatId)
    }
  })
  async function open(target: ChatTarget) {
    const result = await navigator.open(target)
    if (!result.ok) host.reportChatError?.(result.error.message)
  }
  return {
    open,
    openings,
    start: async () => {
      await archive.open('')
    },
  }
}

function saveState(state: AgentTabState) {
  const { draft, history } = state
  const question = draft.userQuestion.value
  const model = draft.getSavedModel()
  if (!history) return createSavedConversation(question, state.addresses.turns.value, model)
  const legacy = history.session.getLegacy()
  if (legacy) return { ...legacy, question, model }
  return {
    chatId: history.chatId.value,
    isArchived: history.session.isArchived.value,
    question,
    model,
    turns: [],
  }
}

/**
 * The agent kind as the window keeps it. Each tab holds a conversation made by `createState` and is
 * drawn by `component`; `setDraft` writes the question of the tab of an id.
 */
export function createAgentKind(
  host: AgentChatHost,
  createState: (deps: AgentTabDeps) => AgentTabState,
  component: Component,
) {
  const states = new Map<string, AgentTabState>()
  const navigation = createHistoryNavigation(host, states)
  const openTab = (
    path: string,
    id: string,
    saved?: Parameters<typeof parseSavedConversation>[0],
  ) => {
    const snapshot = parseSavedConversation(saved)
    const addressed = getChatId(path)
    const deps = createAgentTabDeps(host)
    const chatId =
      getChatId(snapshot.chatId ? `numen://chat/${snapshot.chatId}` : path) ?? crypto.randomUUID()
    const state =
      host.history && navigation
        ? createState({
            ...deps,
            openChat: (target) => {
              navigation.open(target).catch(() => host.reportChatError?.(words.chatUnavailable))
            },
            history: {
              api: host.history.api,
              search: host.history.search,
              chatId,
              open: navigation.open,
              start: navigation.start,
              close: () => host.history?.close(id),
            },
          })
        : createState(deps)
    state.draft.restore(snapshot)
    states.set(id, state)
    const opening = navigation?.openings.get(chatId)
    if (state.history) {
      const restored = addressed && !saved ? { ...snapshot, isArchived: true } : snapshot
      state.history.session.restore(restored, id, opening).catch(() => {
        host.reportChatError?.(words.chatUnavailable)
      })
    }
    return state
  }
  const kind: TabKindRegistration<AgentTabState> = {
    kind: AGENT,
    component,
    title: words.agent,
    icon: Bot,
    isTool: true,
    placement: { pane: 'aside', order: 0 },
    ...(navigation
      ? {
          getIdentity: (path: string) => getChatId(path) ?? crypto.randomUUID(),
          getOpenTab: (state: AgentTabState) => ({
            path: `numen://chat/${state.history!.chatId.value}`,
          }),
        }
      : {}),
    open: openTab,
    getState: saveState,
    getTitle: getAgentTitle,
    onClose: (state, id) => {
      state.agents?.stopReasoning()
      state.conversation.stop()
      states.delete(id)
      return true
    },
    onDestroy: (state, id) => {
      state.agents?.stopReasoning()
      state.conversation.stop()
      states.delete(id)
    },
    getTarget: () => host.workspace.getNoteInFocus(),
    receiveText: (state, text) => state.draft.setQuestion(text),
  }
  const setDraft = (id: string, text: string): void => states.get(id)?.draft.setQuestion(text)
  return { kind, setDraft, openChat: navigation?.open }
}
