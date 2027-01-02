import { asFailure, asValue } from '@numen/result'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'
import type { FeedbackApi, FeedbackDevice } from '../lib/feedback'

/** Feedback sent through the plugin service named `service`. */
export function createFeedbackApi(
  plugins: PluginCaller,
  service: string,
  device: FeedbackDevice,
): FeedbackApi {
  return {
    device,
    async send(item) {
      const answer = await plugins.call<object, object>(service, 'SendFeedback', {
        ...item,
        ...device,
      })
      return answer.ok ? asValue(undefined) : asFailure(getFailureText(service, answer.error))
    },
  }
}
