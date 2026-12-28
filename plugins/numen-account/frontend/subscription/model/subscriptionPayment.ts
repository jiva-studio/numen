import { onScopeDispose, ref, watch } from 'vue'
import { formatErrorMessage, type PluginIdentity } from '@numen/plugin-sdk'
import { getFailureCode } from '../../api/failure'
import { createPoller, GLOBAL_TIMER, type Timer } from '../../api/polling'
import { t } from '../../lib/t'
import type { SubscriptionClient } from '../api/subscription'
import { subscriptionClient } from '../api/wire'
import { createRequestIds, type RequestIds } from './requestIds'
import type { useSubscriptionSession } from './subscriptionSession'

const DEFAULT_POLL_EVERY_MS = 3000
const DEFAULT_POLL_LIMIT_MS = 600_000

export interface SubscriptionPaymentOptions {
  readonly client?: SubscriptionClient | undefined
  readonly openExternal: PluginIdentity['openExternal']
  readonly pollEveryMs?: number | undefined
  readonly pollLimitMs?: number | undefined
  readonly timer?: Timer | undefined
  readonly requestIds?: RequestIds | undefined
}

function createPaymentPoller(
  options: Pick<SubscriptionPaymentOptions, 'timer'> & { pollEveryMs: number; pollLimitMs: number },
  session: Pick<ReturnType<typeof useSubscriptionSession>, 'waiting' | 'problem'>,
  onFail: (failure: unknown) => void,
) {
  return createPoller({
    timer: options.timer ?? GLOBAL_TIMER,
    delayMs: options.pollEveryMs,
    onFail,
    limit: {
      afterMs: options.pollLimitMs,
      onReached: () => {
        session.waiting.value = false
        session.problem.value = () => t('payment.notSeen')
      },
    },
  })
}

/**
 * The purchase of a plan: it opens the payment page in the browser, then asks the server every few seconds until the
 * subscription is active and renews, the limit passes, the person stops waiting or the server setting changes.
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
    requestIds = createRequestIds(),
  } = options
  const { account, waiting, problem } = session
  const starting = ref(false)
  let attempt = 0

  const reportFailure = (failure: unknown): void => {
    problem.value = formatErrorMessage(failure)
  }
  const poller = createPaymentPoller(
    { ...options, pollEveryMs, pollLimitMs },
    session,
    reportFailure,
  )

  function endPaymentPoll(): void {
    poller.stop()
    waiting.value = false
  }

  async function poll(): Promise<void> {
    await session.actions.readIfReachable()
    if (!waiting.value) return
    if (account.phase.value === 'active' && account.billing.value.isCanceled !== true)
      endPaymentPoll()
    else poller.runAgain(poll)
  }

  function beginPaymentPoll(): void {
    waiting.value = true
    poller.start(poll)
  }

  async function openCheckout(offer: string, isCurrent: () => boolean): Promise<void> {
    const url = await client.createCheckout(offer, requestIds.getRequestId(`checkout:${offer}`))
    requestIds.endAction()
    if (!isCurrent()) return
    const opened = await openExternal(url)
    if (!isCurrent()) return
    if (opened.ok) {
      beginPaymentPoll()
      return
    }
    const { error } = opened.error
    problem.value = () => t(`page.notOpened.${error}`)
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
