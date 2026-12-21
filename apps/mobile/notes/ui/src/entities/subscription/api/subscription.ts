/**
 * The subscription calls of the plugin Numen Account: the subscription of the identity, the plans, the payment page
 * of a plan, the move to another plan, the renewal of a cancelled subscription and the page where the payment
 * provider manages it. A call that changes something carries the id of the action, so a retry is not done twice: an
 * action that failed keeps its id until it succeeds, and another action takes a new one.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import type { PluginCaller } from '@/shared/api/pluginService'
import {
  readPlans,
  readSubscription,
  type ServedPlan,
  type ServedSubscription,
  type Subscription,
  type SubscriptionPlan,
} from '../lib/subscription'

export interface SubscriptionApi {
  getSubscription(): Promise<Result<Subscription | null, string>>
  listPlans(): Promise<Result<readonly SubscriptionPlan[], string>>
  /** The address of the payment page of the plan. */
  createCheckout(plan: string): Promise<Result<string, string>>
  changePlan(plan: string): Promise<Result<Subscription | null, string>>
  resume(): Promise<Result<Subscription | null, string>>
  /** The address of the page of the payment provider where the subscription is managed. */
  createPortal(): Promise<Result<string, string>>
}

export function createSubscriptionApi(
  plugins: PluginCaller,
  service: string,
  createId: () => string = () => crypto.randomUUID(),
): SubscriptionApi {
  async function call<Res>(method: string, request: object): Promise<Result<Res, string>> {
    const answer = await plugins.call<object, Res>(service, method, request)
    return answer.ok ? asValue(answer.value) : asFailure(answer.error.message)
  }

  let unfinished: { readonly action: string; readonly requestId: string } | undefined

  async function callAction<Res>(method: string, request: object): Promise<Result<Res, string>> {
    const action = `${method} ${JSON.stringify(request)}`
    const requestId = unfinished?.action === action ? unfinished.requestId : createId()
    unfinished = { action, requestId }
    const answer = await call<Res>(method, { ...request, requestId })
    if (answer.ok && unfinished.requestId === requestId) unfinished = undefined
    return answer
  }

  async function mutate(method: string, request: object): Promise<Result<Subscription | null, string>> {
    const answer = await callAction<{ subscription: ServedSubscription }>(method, request)
    return answer.ok ? asValue(readSubscription(answer.value.subscription)) : answer
  }

  return {
    getSubscription: async () => {
      const answer = await call<ServedSubscription>('GetSubscription', {})
      return answer.ok ? asValue(readSubscription(answer.value)) : answer
    },
    listPlans: async () => {
      const answer = await call<{ plans?: readonly ServedPlan[] }>('ListPlans', {})
      return answer.ok ? asValue(readPlans(answer.value.plans ?? [])) : answer
    },
    createCheckout: async (plan) => {
      const answer = await callAction<{ checkoutUrl: string }>('CreateCheckout', { plan })
      return answer.ok ? asValue(answer.value.checkoutUrl) : answer
    },
    changePlan: (plan) => mutate('ChangePlan', { plan }),
    resume: () => mutate('ResumeSubscription', {}),
    createPortal: async () => {
      const answer = await call<{ portalUrl: string }>('CreatePortalSession', {})
      return answer.ok ? asValue(answer.value.portalUrl) : answer
    },
  }
}
