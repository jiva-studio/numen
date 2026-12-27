import { createApi, type Api } from '@numen/plugin-sdk'
import { chathistory } from '@numen/plugin-sdk/contracts'

export function createChatHistoryApi(
  getVaultId: () => string,
  api: Api = createApi(chathistory.PLUGIN_ID),
): chathistory.ChatHistoryApi {
  return chathistory.createClient(getVaultId, {
    call: (method, request, options) => api.call(method, request, options),
    stream: (method, request, signal) => api.stream(method, request, { signal }),
  })
}
