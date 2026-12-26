import { chathistory } from '@numen/plugin-sdk/contracts'
import type { PluginCaller } from '@/shared/api/pluginService'

export function createChatHistoryApi(
  plugins: PluginCaller,
  service: string,
  getVaultId: () => string,
): chathistory.ChatHistoryApi {
  return chathistory.createClient(getVaultId, {
    call: (method, request, options) => plugins.call(service, method, request, options),
    stream: (method, request, signal) => plugins.stream(service, method, request, signal),
  })
}
