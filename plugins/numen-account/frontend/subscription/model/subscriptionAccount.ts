import { ref, type Ref } from 'vue'
import type { PlanResponse, SubscriptionResponse } from '../api/subscription'
import type {
  SubscriptionDates,
  SubscriptionPhase,
  SubscriptionStatus,
} from '../lib/subscriptionView'

const NO_DATES: SubscriptionDates = { periodEnd: '', writesEnd: '', deleteAt: '' }

const NO_IDENTITY: SubscriptionResponse = {
  hasIdentity: false,
  isChosen: false,
  phase: '',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
}

type Billing = Pick<
  SubscriptionResponse,
  'role' | 'actions' | 'isCanceled' | 'store' | 'isPaymentFailed'
> & {
  readonly isChosen?: boolean
}

/**
 * What the card knows of the identity: the last answer of the server and the plans it sells. The isChosen of billing is
 * whether the person chose on this device to use the account server; before that the server is not asked and the phase
 * is empty.
 */
export interface SubscriptionAccount {
  readonly status: Ref<SubscriptionStatus>
  readonly phase: Ref<SubscriptionPhase | ''>
  readonly dates: Ref<SubscriptionDates>
  readonly plan: Ref<string>
  readonly quotaBytes: Ref<number>
  readonly usedBytes: Ref<number>
  readonly billing: Ref<Billing>
  readonly plans: Ref<readonly PlanResponse[]>
}

export function createAccount(): SubscriptionAccount {
  return {
    status: ref<SubscriptionStatus>('loading'),
    phase: ref<SubscriptionPhase | ''>(''),
    dates: ref<SubscriptionDates>(NO_DATES),
    plan: ref(''),
    quotaBytes: ref(0),
    usedBytes: ref(0),
    billing: ref<Billing>({}),
    plans: ref<readonly PlanResponse[]>([]),
  }
}

/** Whether the person chose on this device to use the account server, as the last answer said. */
export function isChosen(account: SubscriptionAccount): boolean {
  return account.billing.value.isChosen === true
}

/** Whether the subscription was bought in an app store, where alone the person can renew or cancel it while it runs. */
export function isInAppStore(account: SubscriptionAccount): boolean {
  const { store } = account.billing.value
  return store !== undefined && store !== 'website'
}

/** Whether the subscription was bought in Google Play. */
export function isInGooglePlay(account: SubscriptionAccount): boolean {
  return account.billing.value.store === 'googlePlay'
}

/** Whether a payment failed that the store may still charge, so the server refuses a new purchase. */
export function isPaymentFailed(account: SubscriptionAccount): boolean {
  return account.billing.value.isPaymentFailed === true
}

/** Whether the subscription is not over: its paid period or its grace runs, or its store still collects a failed payment. */
export function isRunning(account: SubscriptionAccount): boolean {
  const phase = account.phase.value
  return phase === 'active' || phase === 'grace' || isPaymentFailed(account)
}

/** Whether the App Store charges the subscription again: it was bought there, runs and was not canceled. */
export function isChargedByAppStore(account: SubscriptionAccount): boolean {
  const { store, isCanceled } = account.billing.value
  return store === 'appStore' && isRunning(account) && isCanceled !== true
}

/** Takes the answer of the server: an account without an identity has no phase, plan or space. */
export function applyAnswer(account: SubscriptionAccount, answer: SubscriptionResponse): void {
  account.billing.value = answer.hasIdentity
    ? {
        role: answer.role,
        actions: answer.actions,
        isCanceled: answer.isCanceled,
        store: answer.store,
        isPaymentFailed: answer.isPaymentFailed,
        isChosen: answer.isChosen,
      }
    : {}
  account.status.value = answer.hasIdentity ? 'ready' : 'noIdentity'
  account.phase.value = answer.hasIdentity ? answer.phase : ''
  account.dates.value = answer.hasIdentity
    ? { periodEnd: answer.periodEndAt, writesEnd: answer.writesEndAt, deleteAt: answer.deleteAt }
    : NO_DATES
  account.plan.value = answer.hasIdentity ? answer.plan : ''
  account.quotaBytes.value = answer.hasIdentity ? answer.quotaBytes : 0
  account.usedBytes.value = answer.hasIdentity ? answer.usedBytes : 0
}

/** Takes that this device has no identity, as an answer of the server for a device without one would. */
export function clearAccount(account: SubscriptionAccount): void {
  applyAnswer(account, NO_IDENTITY)
}
