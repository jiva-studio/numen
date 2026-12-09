import { ref } from 'vue'
import { formatErrorMessage } from '@numen/plugin-sdk'
import type { SubscriptionClient, SubscriptionResponse } from '../api/subscription'
import { WORDS as words } from '../words'
import { applyAnswer, isSyncChosen, type SubscriptionAccount } from './subscriptionAccount'
import { isServerAway } from './serverFailure'

/** The plans the server sells, read once after each clear: an empty answer or a failure is not asked again by itself. */
function createPlanCatalog(client: SubscriptionClient, account: SubscriptionAccount) {
  const problem = ref('')
  let version = 0
  let isAsked = false

  function clear(): void {
    version++
    isAsked = false
    account.plans.value = []
    problem.value = ''
  }

  async function load(): Promise<void> {
    const loading = ++version
    isAsked = true
    try {
      const plans = await client.listPlans()
      if (loading !== version) return
      account.plans.value = plans
      problem.value = account.plans.value.length === 0 ? words.noPlans : ''
    } catch (failure) {
      if (loading !== version) return
      account.plans.value = []
      problem.value = words.plansNotLoaded(formatErrorMessage(failure))
    }
  }

  return { problem, clear, load, isAsked: (): boolean => isAsked }
}

/**
 * Reads the subscription into the account. A change of the account (plan, key, server) supersedes the reads in
 * flight, so an answer that was asked before the change never overwrites it.
 */
export function createSubscriptionReader(client: SubscriptionClient, account: SubscriptionAccount) {
  const catalog = createPlanCatalog(client, account)
  let version = 0

  /** The first answer after the choice of Numen Sync keeps the plans the person opened before it. */
  function hasBillingChange(answer: SubscriptionResponse): boolean {
    return (
      isSyncChosen(account) &&
      (account.phase.value !== answer.phase ||
        account.plan.value !== answer.plan ||
        account.billing.value.role !== answer.role ||
        account.billing.value.isTrial !== answer.isTrial)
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
    if (answer.hasIdentity && answer.isSyncChosen && !catalog.isAsked())
      await catalog.load()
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
    } catch (failure) {
      if (asked === version) {
        const isAway = isServerAway(failure)
        account.status.value = isAway ? 'unreachable' : 'failed'
        account.failure.value = isAway ? '' : formatErrorMessage(failure)
      }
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

  /**
   * The person opened the plans: they are asked for, which chooses Numen Sync on this device, and the subscription is
   * read again, so the card follows what the server now says.
   */
  async function openPlans(): Promise<void> {
    catalog.clear()
    await catalog.load()
    await refresh()
  }

  function reset(): void {
    version++
    catalog.clear()
  }

  return {
    plansProblem: catalog.problem,
    openPlans,
    getVersion: (): number => version,
    refresh,
    readIfReachable,
    applyIfCurrent,
    recover,
    reset,
  }
}

export type SubscriptionReader = ReturnType<typeof createSubscriptionReader>
