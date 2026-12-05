import { ref } from 'vue'
import type { SubscriptionClient, SubscriptionResponse } from '../api/subscription'
import { WORDS as words } from '../words'
import {
  applyAnswer,
  getMessage,
  type SubscriptionAccount,
} from './subscriptionAccount'

/** The plans the server offers; each load that a newer clear or load overtakes is dropped. */
function createPlanCatalog(client: SubscriptionClient, account: SubscriptionAccount) {
  const problem = ref('')
  let version = 0

  function clear(): void {
    version++
    account.plans.value = []
    problem.value = ''
  }

  async function load(): Promise<void> {
    const loading = ++version
    try {
      const plans = await client.listPlans()
      if (loading !== version) return
      account.plans.value = plans
      problem.value = account.plans.value.length === 0 ? words.noPlans : ''
    } catch (failure) {
      if (loading !== version) return
      account.plans.value = []
      problem.value = words.plansNotLoaded(getMessage(failure))
    }
  }

  return { problem, clear, load }
}

/**
 * Reads the subscription into the account. A change of the account (plan, key, server) supersedes the reads in
 * flight, so an answer that was asked before the change never overwrites it.
 */
export function createSubscriptionReader(client: SubscriptionClient, account: SubscriptionAccount) {
  const catalog = createPlanCatalog(client, account)
  let version = 0

  function hasBillingChange(answer: SubscriptionResponse): boolean {
    return (
      account.phase.value !== answer.phase ||
      account.plan.value !== answer.plan ||
      account.billing.value.role !== answer.role ||
      account.billing.value.isTrial !== answer.isTrial
    )
  }

  async function apply(answer: SubscriptionResponse, shouldReloadPlans = false): Promise<void> {
    if (
      shouldReloadPlans ||
      !answer.hasIdentity ||
      account.status.value !== 'ready' ||
      hasBillingChange(answer)
    )
      catalog.clear()
    applyAnswer(account, answer)
    if (answer.hasIdentity && account.plans.value.length === 0) await catalog.load()
  }

  async function read(): Promise<void> {
    const asked = version
    const answer = await client.getSubscription()
    if (asked !== version) return
    await apply(answer)
  }

  async function readIfReachable(): Promise<boolean> {
    try {
      await read()
      return true
    } catch {
      return false
    }
  }

  async function refresh(): Promise<boolean> {
    const asked = version
    try {
      await read()
    } catch {
      if (asked === version) account.status.value = 'unreachable'
      return false
    }
    return true
  }

  async function applyIfCurrent(asked: number, answer: SubscriptionResponse): Promise<void> {
    if (asked !== version) return
    version++
    await apply(answer, true)
  }

  async function recover(): Promise<boolean> {
    const recovery = ++version
    await readIfReachable()
    return recovery === version
  }

  function reset(): void {
    version++
    catalog.clear()
  }

  return {
    plansProblem: catalog.problem,
    getVersion: (): number => version,
    refresh,
    readIfReachable,
    applyIfCurrent,
    recover,
    reset,
  }
}

export type SubscriptionReader = ReturnType<typeof createSubscriptionReader>
