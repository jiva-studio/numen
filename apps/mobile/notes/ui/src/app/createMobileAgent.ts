import { reportFailure, runInBackground } from '@numen/ui'
import { createAiPermissionApi } from '@/entities/ai-permission'
import { createAgentApi, createChatHistoryApi } from '@/features/agent-chat'
import { createAgentClients, type startCore } from '@/shared/api/clients'

/** The agent of the phone, with the permission to send data to AI companies, which is read at once. */
export function createMobileAgent(
  core: Awaited<ReturnType<typeof startCore>>,
  getVaultId: () => string,
  readLimitLine: () => Promise<string | undefined>,
) {
  const agent = createAgentApi(createAgentClients(core.transport), readLimitLine)
  const permission = createAiPermissionApi(
    core.plugins,
    core.computeService,
    core.legal.computePrivacy,
  )
  runInBackground(permission.load(), reportFailure)
  return {
    permission,
    ask: agent.ask,
    listModels: agent.listModels,
    undo: agent.undo,
    readRunReplies: agent.readRunReplies,
    createChatHistory: () =>
      createChatHistoryApi(core.plugins, core.chatHistoryService, getVaultId),
  }
}
