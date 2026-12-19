import { computed, watch } from 'vue'
import { formatErrorMessage, type PluginIdentity, type PluginSettings } from '@numen/plugin-sdk'
import type { Timer } from '../../api/polling'
import type { AccountData } from '../../types'
import type { SubscriptionClient } from '../api/subscription'
import { useSubscriptionOffers } from './subscriptionOffers'
import { useSubscriptionRenewal } from './subscriptionRenewal'
import { createRequestIds } from './requestIds'
import {
  getSubscriptionChanges,
  useSubscriptionPayment,
  type SubscriptionPaymentOptions,
} from './subscriptionPayment'
import { useSubscriptionSession, type SubscriptionSessionOptions } from './subscriptionSession'
import { useSubscriptionSummary } from './subscriptionSummary'

export interface UseSubscriptionOptions {
  readonly client?: SubscriptionClient | undefined
  readonly accountData?: AccountData | undefined
  readonly openExternal: PluginIdentity['openExternal']
  readonly isPurchaseBlocked?: boolean | undefined
  readonly now?: (() => Date) | undefined
  readonly pollEveryMs?: number | undefined
  readonly pollLimitMs?: number | undefined
  readonly refreshMs?: SubscriptionSessionOptions['refreshMs']
  readonly onWake?: SubscriptionSessionOptions['onWake']
  readonly getTime?: SubscriptionSessionOptions['getTime']
  readonly settings?: Pick<PluginSettings, 'get' | 'onChange'> | undefined
  readonly timer?: Timer | undefined
  readonly syncStatus?: SubscriptionPaymentOptions['syncStatus']
  readonly hasIdentity?: (() => boolean | undefined) | undefined
}

/**
 * The subscription card: the account as the server tells it, the plans it offers, the purchase, the renewal and what the card says.
 * With account data it also holds the deletion of the cloud data; once this device deleted it the server stops
 * answering the subscription, so the card stops asking. It reads again on subscriptionChanges. hasIdentity is whether this device has an identity as the status
 * of the sync last said, undefined before its first answer: the identity is deleted and made outside the card, so the
 * card follows it, drops the account of a deleted identity at once and reads the account again.
 */
export function useSubscription(options: UseSubscriptionOptions) {
  const { accountData } = options
  const requestIds = createRequestIds()
  const session = useSubscriptionSession({
    ...options,
    requestIds,
    isPaused: () => accountData?.state.isDeleted.value === true,
  })
  const payment = useSubscriptionPayment({ ...options, requestIds }, session)
  const offers = useSubscriptionOffers(session.account, options.isPurchaseBlocked)
  const renewal = useSubscriptionRenewal({
    account: session.account,
    isPurchaseBlocked: options.isPurchaseBlocked === true,
    canBuy: offers.canBuy,
    canResume: offers.actions.canResume,
    resume: session.actions.resume,
    startPurchase: payment.startPurchase,
  })
  const summary = useSubscriptionSummary(
    session.account,
    session.server,
    options.isPurchaseBlocked,
    session.problems.read,
  )

  async function start(): Promise<void> {
    if (accountData !== undefined) await accountData.actions.load()
    await session.actions.load()
  }

  if (options.hasIdentity !== undefined)
    watch(options.hasIdentity, (hasIdentity) => {
      if (hasIdentity === undefined || !session.actions.applyIdentity(hasIdentity)) return
      session.problem.value = ''
      if (!hasIdentity) payment.cancel()
      run(start)
    })

  /** Runs an action of the card and shows what it failed with where the card shows the problem of the account. */
  function run(action: () => Promise<unknown> | undefined): void {
    action()?.catch((failure: unknown) => {
      session.problem.value = formatErrorMessage(failure)
    })
  }

  watch(
    computed(() => getSubscriptionChanges(options.syncStatus)),
    (_changes, before) => {
      if (session.isChanging.value || (before !== undefined && isFollowing())) {
        run(session.actions.readIfReachable)
      }
    },
  )

  function isFollowing(): boolean {
    return !session.waiting.value && accountData?.state.isDeleted.value !== true
  }

  return { session, payment, offers, renewal, summary, accountData, start, run }
}

/** Runs a purchase or the link of a key once the backup of the identity is made, as requireBackup asks. */
export function runAfterBackup(
  requireBackup: ((action: () => Promise<unknown>) => Promise<void>) | undefined,
  action: () => Promise<unknown>,
): Promise<unknown> {
  return requireBackup === undefined ? action() : requireBackup(action)
}
