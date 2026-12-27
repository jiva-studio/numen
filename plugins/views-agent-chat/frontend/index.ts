import {
  definePlugin,
  type HostServices,
  type PluginContext,
  formatErrorMessage,
} from '@numen/plugin-sdk'
import { conversationview } from '@numen/plugin-sdk/contracts'
import { runInBackground } from '@numen/ui'
import { useConversation } from './thread'
import AgentTab from './ui/AgentTab.vue'
import ConversationView from './ui/ConversationView.vue'
import { AGENT, createAgentKind } from './model/kind'
import { useAgentConversation } from './model/useAgentConversation'
import { createSettingsOpener } from './model/settings'
import { createAgentList, useAgentChoice } from './model/agents'
import { WORDS } from './words'
import { createChatHistoryApi } from './api/history'
import { readChatTarget } from './lib/chatTarget'
import { createChatSearch } from './api/search'
import type { AgentTabState } from './model/useAgentConversation'

export { AgentTab }
export { AGENT, createAgentKind } from './model/kind'
export { ConversationView }
export { useAgentConversation } from './model/useAgentConversation'
export * from './types'
export { WORDS } from './words'

/** The key of the setting of the rows the turns of the chat go through. */
const AGENTS_SETTING = 'connections'

export function activate(plugin: PluginContext, host: HostServices): void {
  plugin.register.addView({ capability: conversationview.CAPABILITY, component: ConversationView })
  const { workspace } = host.ui
  if (!workspace) return
  const { connections } = host.work
  const { relations } = host.vault
  if (!connections || !relations) {
    throw new Error('an agent chat requires a window, its connections and the links of the vault')
  }
  const agents = createAgentList(connections, WORDS)
  const reloadAgents = () =>
    runInBackground(agents.reload(), (error) =>
      host.ui.notices.show(formatErrorMessage(error), 'error'),
    )
  plugin.settings.onChange(AGENTS_SETTING, reloadAgents)
  // A host that tells of changes of the connections lists the agents now and again on each change; one
  // that does not lists them for each tab it opens.
  const hasChangeSignal = connections.onChange !== undefined
  connections.onChange?.(reloadAgents)
  if (hasChangeSignal) reloadAgents()
  const getVaultId = () => host.vault.vaults?.getState().current?.id ?? ''
  const history =
    getVaultId() && host.tabs.open
      ? {
          api: createChatHistoryApi(getVaultId),
          search: createChatSearch(host.search),
          open: (path: string) => host.tabs.open?.(AGENT, path),
          close: (id: string) => host.tabs.close(id),
        }
      : undefined
  const agentKind = createAgentKind(
    {
      workspace,
      relations,
      openSettings: createSettingsOpener(plugin, host.ui),
      ...(history ? { history } : {}),
      reportChatError: (message) => host.ui.notices.show(message, 'error'),
    },
    (deps) => {
      if (!hasChangeSignal) reloadAgents()
      const choice = useAgentChoice(connections, agents)
      const conversation = useConversation({
        connections,
        words: WORDS,
        conversation: deps.history?.chatId ?? `conversation:${crypto.randomUUID()}`,
        ...(deps.history
          ? {
              vault: getVaultId(),
              reserve: (question: string) => state.history!.session.reserve(question),
            }
          : {}),
        getPreferredRow: choice.getPreferredRow,
      })
      const state: AgentTabState = useAgentConversation(conversation, deps, choice)
      return state
    },
    AgentTab,
  )
  plugin.register.addTabKind(agentKind.kind)

  plugin.register.addCommand({
    id: 'chat.open',
    handler: async (note, _itemId, values) => {
      if (values?.['group-id'] !== undefined) {
        const target = readChatTarget(values)
        if (!target || !agentKind.openChat) {
          host.ui.notices.show(WORDS.chatUnavailable, 'error')
          return
        }
        await agentKind.openChat(target)
        return
      }
      await host.tabs.open?.(AGENT, note.path)
    },
  })
  /** A question about a note, written into the conversation the user was last in. */
  plugin.register.addCommand({
    id: 'note.ask',
    handler: async (note) => {
      const id = await host.tabs.navigate?.(AGENT, note.path)
      if (id) agentKind.setDraft(id, `${note.path} — `)
    },
  })
}

export default definePlugin({
  activate,
})
