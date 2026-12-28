import { chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure } from '@numen/result'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'

export function createChatHistoryApi(
  plugins: PluginCaller,
  service: string,
  getVaultId: () => string,
): chathistory.ChatHistoryApi {
  return chathistory.createClient(getVaultId, {
    async call(method, request, options) {
      const answer = await plugins.call(service, method, request, options)
      if (answer.ok) return answer
      return asFailure({ code: answer.error.code, message: getFailureText(service, answer.error) })
    },
    async *stream(method, request, signal) {
      const failure = yield* plugins.stream(service, method, request, signal)
      return failure && { code: failure.code, message: getFailureText(service, failure) }
    },
  })
}
