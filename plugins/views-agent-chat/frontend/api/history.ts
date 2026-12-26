import { createApi, type Api } from '@numen/plugin-sdk'
import { chathistory } from '@numen/plugin-sdk/contracts'

const SERVICE = 'md.numen.agents.chat.history'

export function createChatHistoryApi(
  getVaultId: () => string,
  api: Api = createApi(SERVICE),
): chathistory.ChatHistoryApi {
  return chathistory.createClient(getVaultId, {
    call: (method, request, options) => api.call(method, request, options),
    stream: (method, request, signal) => api.stream(method, request, { signal }),
  })
}
