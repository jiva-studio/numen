import { onScopeDispose, ref, watch } from 'vue'
import { formatErrorMessage, type PluginIdentity } from '@numen/plugin-sdk'
import { getFailureCode, type SubscriptionClient } from '../api/subscription'
import { subscriptionClient } from '../api/wire'
import { WORDS as words } from '../words'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'
import type { useSubscriptionSession } from './subscriptionSession'

const DEFAULT_POLL_EVERY_MS = 3000
const DEFAULT_POLL_LIMIT_MS = 600_000
const MAX_POLL_EVERY_MS = 30_000

export interface SubscriptionPaymentOptions {
  readonly client?: SubscriptionClient | undefined
  readonly openExternal: PluginIdentity['openExternal']
  readonly pollEveryMs?: number | undefined
  readonly pollLimitMs?: number | undefined
  readonly timer?: Timer | undefined
}

/**
 * The purchase of a plan: it opens the payment page in the browser, then asks the server until the
 * subscription is active, the limit passes, the person stops waiting or the server setting changes. It asks less often
 * the longer the payment takes.
 */
export function useSubscriptionPayment(
  options: SubscriptionPaymentOptions,
  session: ReturnType<typeof useSubscriptionSession>,
) {
  const {
    client = subscriptionClient,
    openExternal,
    pollEveryMs = DEFAULT_POLL_EVERY_MS,
    pollLimitMs = DEFAULT_POLL_LIMIT_MS,
  } = options
  const { account, waiting, problem } = session
  const { readIfReachable } = session.actions
  const starting = ref(false)
  let attempt = 0
  let polls = 0

  const isPaid = (): boolean => account.phase.value === 'active'

  function reportProblem(failure: unknown): void {
    problem.value = formatErrorMessage(failure)
  }

  const poller = createPoller({
    timer: options.timer ?? GLOBAL_TIMER,
    delayMs: () => Math.min(pollEveryMs * 2 ** polls, MAX_POLL_EVERY_MS),
    onFail: reportProblem,
    limit: {
      afterMs: pollLimitMs,
      onReached: () => {
        waiting.value = false
        problem.value = words.paymentNotSeen
      },
    },
  })

  function endPaymentPoll(): void {
    poller.stop()
    waiting.value = false
  }

  async function poll(): Promise<void> {
    polls += 1
    await readIfReachable()
    if (!waiting.value) return
    if (isPaid()) {
      endPaymentPoll()
      return
    }
    poller.runAgain(poll)
  }

  function beginPaymentPoll(): void {
    waiting.value = true
    polls = 0
    poller.start(poll)
  }

  async function openCheckout(offer: string, isCurrent: () => boolean): Promise<void> {
    const url = await client.createCheckout(offer)
    if (!isCurrent()) return
    const opened = await openExternal(url)
    if (!isCurrent()) return
    if (opened.ok) beginPaymentPoll()
    else problem.value = words.pageNotOpened[opened.error.error]
  }

  async function startPurchase(offer: string): Promise<void> {
    if (waiting.value || starting.value) return
    problem.value = ''
    starting.value = true
    attempt += 1
    const current = attempt
    const isCurrent = (): boolean => current === attempt
    try {
      await openCheckout(offer, isCurrent)
    } catch (failure) {
      if (!isCurrent()) return
      if (getFailureCode(failure) === 'already_exists') await session.actions.load()
      else problem.value = formatErrorMessage(failure)
    } finally {
      if (isCurrent()) starting.value = false
    }
  }

  /** Stops waiting for the payment: the payment page stays closed when it is not open yet, and the server is asked no more. */
  function cancel(): void {
    attempt += 1
    starting.value = false
    endPaymentPoll()
  }

  watch(session.server, cancel)
  onScopeDispose(cancel)

  return { waiting, starting, startPurchase, cancel }
}
