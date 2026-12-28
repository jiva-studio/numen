import { chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure } from '@numen/result'
import type { PluginCaller } from '@/shared/api/pluginService'
import { translateFailure } from './translateFailure'

export function createChatHistoryApi(
  plugins: PluginCaller,
  service: string,
  getVaultId: () => string,
): chathistory.ChatHistoryApi {
  return chathistory.createClient(getVaultId, {
    async call(method, request, options) {
      const answer = await plugins.call(service, method, request, options)
      return answer.ok ? answer : asFailure(translateFailure(service, answer.error))
    },
    async *stream(method, request, signal) {
      const failure = yield* plugins.stream(service, method, request, signal)
      return failure && translateFailure(service, failure)
    },
  })
}
