import { createAgentApi, createChatHistoryApi } from '@/features/agent-chat'
import { createAgentClients, type startCore } from '@/shared/api/clients'

export function createMobileAgent(
  core: Awaited<ReturnType<typeof startCore>>,
  getVaultId: () => string,
  readLimitLine: () => Promise<string | undefined>,
) {
  return {
    ...createAgentApi(createAgentClients(core.transport), readLimitLine),
    createChatHistory: () => createChatHistoryApi(core.plugins, core.chatHistoryService, getVaultId),
  }
}
