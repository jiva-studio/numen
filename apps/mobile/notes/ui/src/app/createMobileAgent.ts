import { createAgentApi, createChatHistoryApi, createChatSearch } from '@/features/agent-chat'
import { createAgentClients, type MobileClients, type startCore } from '@/shared/api/clients'

export function createMobileAgent(
  core: Awaited<ReturnType<typeof startCore>>,
  getVaultId: () => string,
  readLimitLine: () => Promise<string | undefined>,
  search: MobileClients['search'],
) {
  const agent = createAgentApi(createAgentClients(core.transport), readLimitLine)
  return {
    ask: agent.ask,
    listModels: agent.listModels,
    undo: agent.undo,
    readRunReplies: agent.readRunReplies,
    createChatHistory: () =>
      createChatHistoryApi(core.plugins, core.chatHistoryService, getVaultId),
    searchHistory: createChatSearch(search, core.chatHistoryService),
  }
}
