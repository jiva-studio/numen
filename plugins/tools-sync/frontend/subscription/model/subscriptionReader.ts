import { ref } from 'vue'
import { formatErrorMessage } from '@numen/plugin-sdk'
import type { SubscriptionClient, SubscriptionResponse } from '../api/subscription'
import { WORDS as words } from '../../words'
import { applyAnswer, isSyncChosen, type SubscriptionAccount } from './subscriptionAccount'
import { isServerAway } from '../../api/failure'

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
    try {
      const plans = await client.listPlans()
      if (loading !== version) return
      account.plans.value = plans
      isAsked = true
      problem.value = account.plans.value.length === 0 ? words.noPlans : ''
    } catch (failure) {
      if (loading !== version) return
      account.plans.value = []
      problem.value = words.plansNotLoaded(formatErrorMessage(failure))
    }
  }

  return { problem, clear, load, isAsked: (): boolean => isAsked }
}

function hasBillingChange(account: SubscriptionAccount, answer: SubscriptionResponse): boolean {
  return (
    isSyncChosen(account) &&
    (account.phase.value !== answer.phase ||
      account.plan.value !== answer.plan ||
      account.billing.value.role !== answer.role ||
      account.billing.value.isTrial !== answer.isTrial)
  )
}

function getReadFailure(failure: unknown): { status: 'unreachable' | 'failed'; reason: string } {
  return isServerAway(failure)
    ? { status: 'unreachable', reason: '' }
    : { status: 'failed', reason: formatErrorMessage(failure) }
}

/**
 * Reads the subscription into the account. A change of the account (plan, key, server) supersedes the reads in
 * flight, so an answer that was asked before the change never overwrites it. The plans are asked once after each change
 * of the account: an empty answer is not asked again, a failed one is; the first answer after the choice of Numen Sync
 * keeps the plans the person opened before it. A read that throws is unreachable only for a server that did not answer,
 * and failed with its reason for any other failure.
 */
export function createSubscriptionReader(client: SubscriptionClient, account: SubscriptionAccount) {
  const failure = ref('')
  const catalog = createPlanCatalog(client, account)
  let version = 0

  async function apply(answer: SubscriptionResponse, shouldReloadPlans = false): Promise<void> {
    if (
      shouldReloadPlans ||
      !answer.hasIdentity ||
      account.status.value !== 'ready' ||
      hasBillingChange(account, answer)
    )
      catalog.clear()
    applyAnswer(account, answer)
    failure.value = ''
    if (answer.hasIdentity && answer.isSyncChosen && !catalog.isAsked()) await catalog.load()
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
    } catch (error) {
      if (asked === version) {
        const read = getReadFailure(error)
        account.status.value = read.status
        failure.value = read.reason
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
   * read again, so the card follows what the server now says. A read asked before is dropped: its answer predates the
   * choice.
   */
  async function openPlans(): Promise<void> {
    version++
    catalog.clear()
    await catalog.load()
    await refresh()
  }

  function reset(): void {
    version++
    catalog.clear()
  }

  return {
    problems: { plans: catalog.problem, read: failure },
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
