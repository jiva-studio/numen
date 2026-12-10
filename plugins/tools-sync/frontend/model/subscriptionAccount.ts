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
  isSyncChosen: false,
  phase: '',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
}

type Billing = Pick<SubscriptionResponse, 'role' | 'actions' | 'isTrial' | 'isCanceled'> & {
  readonly isSyncChosen?: boolean
}

/**
 * What the card knows of the identity: the last answer of the server and the plans it sells. The isSyncChosen of billing
 * is whether the person chose Numen Sync on this device; before that the server is not asked and the phase is empty.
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

/** Whether the person chose Numen Sync on this device, as the last answer said. */
export function isSyncChosen(account: SubscriptionAccount): boolean {
  return account.billing.value.isSyncChosen === true
}

/** Takes the answer of the server: an account without an identity has no phase, plan or space. */
export function applyAnswer(account: SubscriptionAccount, answer: SubscriptionResponse): void {
  account.billing.value = answer.hasIdentity
    ? {
        role: answer.role,
        actions: answer.actions,
        isTrial: answer.isTrial,
        isCanceled: answer.isCanceled,
        isSyncChosen: answer.isSyncChosen,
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
