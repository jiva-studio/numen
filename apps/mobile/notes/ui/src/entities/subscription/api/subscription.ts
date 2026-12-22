/**
 * The subscription calls of the plugin Numen Account the phone reads: the subscription of the identity with the choice
 * of the account server, and the plans.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import type { PluginCaller } from '@/shared/api/pluginService'
import {
  readPlans,
  readChoice,
  readSubscription,
  type ServedPlan,
  type ServedSubscription,
  type SubscriptionRead,
  type SubscriptionPlan,
} from '../lib/subscription'

export interface SubscriptionApi {
  getSubscription(): Promise<Result<SubscriptionRead, string>>
  listPlans(): Promise<Result<readonly SubscriptionPlan[], string>>
}

export function createSubscriptionApi(plugins: PluginCaller, service: string): SubscriptionApi {
  async function call<Res>(method: string): Promise<Result<Res, string>> {
    const answer = await plugins.call<object, Res>(service, method, {})
    return answer.ok ? asValue(answer.value) : asFailure(answer.error.message)
  }

  return {
    getSubscription: async () => {
      const answer = await call<ServedSubscription>('GetSubscription')
      return answer.ok
        ? asValue({ subscription: readSubscription(answer.value), choice: readChoice(answer.value) })
        : answer
    },
    listPlans: async () => {
      const answer = await call<{ plans?: readonly ServedPlan[] }>('ListPlans')
      return answer.ok ? asValue(readPlans(answer.value.plans ?? [])) : answer
    },
  }
}
