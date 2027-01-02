import { Capacitor } from '@capacitor/core'
import { reportFailure, runInBackground } from '@numen/ui'
import { createAiPermissionApi } from '@/entities/ai-permission'
import { createAgentApi, createChatHistoryApi } from '@/features/agent-chat'
import { createFeedbackApi } from '@/features/feedback'
import { copyText } from '@/shared/api/clipboard'
import { createAgentClients, type startCore } from '@/shared/api/clients'

/**
 * The agent of the phone, with the permission to send data to AI companies, which is read at once, the clipboard its
 * replies are copied to and the feedback on them.
 */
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
    copyText,
    feedback: createFeedbackApi(core.plugins, core.accountService, {
      platform: Capacitor.getPlatform(),
      appVersion: core.appVersion,
    }),
    ask: agent.ask,
    listModels: agent.listModels,
    undo: agent.undo,
    readRunReplies: agent.readRunReplies,
    createChatHistory: () =>
      createChatHistoryApi(core.plugins, core.chatHistoryService, getVaultId),
  }
}
