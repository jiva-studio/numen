/**
 * The JSON messages of the subscription methods the plugin's backend serves, and the client that calls
 * them. Keys and meaning match the Go messages in backend/api; testdata/api holds the fixtures both sides
 * are tested against.
 */
import { ReportedError, type Api, type ApiError } from '@numen/plugin-sdk'

import { read } from '../../api/call'
import { getErrorText } from '../../lib/t'
import type { SubscriptionRole } from '../../types'

import type { BillingPeriod, SubscriptionPhase } from '../lib/subscriptionView'

/** Where the subscription was bought and is managed; other is a store this version does not know. */
type SubscriptionStore = 'website' | 'googlePlay' | 'appStore' | 'other'

export type SubscriptionAction = 'changePlan' | 'openBillingPortal' | 'unlink' | 'resume'

/**
 * The phase is empty when the device has no identity, or when the person did not choose on it to use the account server
 * (isChosen is false): the server is not asked then. A time is RFC 3339, and empty when the server sent none.
 * The plan is the id of the plan, empty while the phase is none. The used bytes may be above the quota.
 * isCanceled is true while the subscription does not renew; it stays active until periodEndAt. The backend leaves it out otherwise.
 * The store is missing when the server sent none. isPaymentFailed is true while the store may still charge a payment that failed.
 */
export interface SubscriptionResponse {
  readonly role?: SubscriptionRole | undefined
  readonly actions?: readonly SubscriptionAction[] | undefined
  readonly hasIdentity: boolean
  readonly isChosen: boolean
  readonly phase: SubscriptionPhase | ''
  readonly periodEndAt: string
  readonly writesEndAt: string
  readonly deleteAt: string
  readonly plan: string
  readonly quotaBytes: number
  readonly usedBytes: number
  readonly isCanceled?: boolean | undefined
  readonly store?: SubscriptionStore | undefined
  readonly isPaymentFailed?: boolean | undefined
}

/** A plan the server sells. The price is for one period in cents of the currency, tax included, and is information only. usageMultiple is its usage as a multiple of the smallest plan, missing when the server does not tell it. storeProducts are the products of the app stores that sell the plan, missing when there is none. */
export interface PlanResponse {
  readonly id: string
  readonly name: string
  readonly quotaBytes: number
  readonly priceCents: number
  readonly currency: string
  readonly isChargedNow?: boolean
  readonly isRecommended?: boolean
  readonly usageMultiple?: number
  readonly period: BillingPeriod
  readonly storeProducts?: readonly StoreProduct[]
}

/** A plan as an app store names it. basePlanId is empty for a store without base plans. */
interface StoreProduct {
  readonly store: SubscriptionStore
  readonly productId: string
  readonly basePlanId: string
}

interface ListPlansResponse {
  readonly plans: readonly PlanResponse[]
}

interface CreateCheckoutResponse {
  readonly checkoutUrl: string
}

interface SubscriptionMutationResponse {
  readonly subscription: SubscriptionResponse
}

/** Why the server did not link the key; a linked key has none. */
export type LinkRefusal =
  | 'noSuchKey'
  | 'keyUsed'
  | 'alreadySubscribed'
  | 'paymentReversed'
  | 'tooManyAttempts'
  | 'billingUnavailable'

/** The subscription of the account after the link, or the refusal and, for too many attempts, the seconds to wait. */
interface LinkSubscriptionResponse {
  readonly subscription: SubscriptionResponse
  readonly refusal?: LinkRefusal | undefined
  readonly retryAfterSeconds?: number | undefined
}

interface CreatePortalSessionResponse {
  readonly portalUrl: string
}

export interface SubscriptionClient {
  getSubscription(): Promise<SubscriptionResponse>
  /** The plans ascending by quota and then by period. */
  listPlans(): Promise<readonly PlanResponse[]>
  /** The address of the payment page for the plan with this id. `requestId` names the action of the person: a retry sends it again. */
  createCheckout(plan: string, requestId: string): Promise<string>
  /** The subscription after the active subscription moved to the plan with this id. `requestId` names the action of the person: a retry sends it again. */
  changePlan(plan: string, requestId: string): Promise<SubscriptionResponse>
  /** The subscription after the release. `requestId` names the action of the person: a retry sends it again. */
  unlinkSubscription(requestId: string): Promise<SubscriptionResponse>
  /** The subscription that renews again after its cancellation is taken back. `requestId` names the action of the person: a retry sends it again. */
  resumeSubscription(requestId: string): Promise<SubscriptionResponse>
  /** The answer of the server to the license key as the person typed it. */
  linkSubscription(licenseKey: string): Promise<LinkSubscriptionResponse>
  /** The address of the page of the payment provider where the person manages the subscription. */
  createPortalSession(): Promise<string>
}

/** A failed call: its sentence and its code, such as `unavailable` or `already_exists`. */
interface SubscriptionFailure extends Error {
  readonly code: string
}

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

const createFailure = (error: ApiError): SubscriptionFailure =>
  Object.assign(new ReportedError(getErrorText(error)), { code: error.code })

export function createSubscriptionClient(api: Api): SubscriptionClient {
  async function call<Req extends object, Res>(method: string, request: Req): Promise<Res> {
    const result = await api.call<Req, Res>(method, request)
    if (!result.ok) throw createFailure(result.error)
    return result.value
  }

  return {
    getSubscription: () =>
      read<Record<string, never>, SubscriptionResponse>(
        api,
        'GetSubscription',
        {},
        { ifNoIdentity: NO_IDENTITY, toError: createFailure },
      ),
    listPlans: async () =>
      (await call<Record<string, never>, ListPlansResponse>('ListPlans', {})).plans,
    createCheckout: async (plan, requestId) =>
      (
        await call<{ plan: string; requestId: string }, CreateCheckoutResponse>('CreateCheckout', {
          plan,
          requestId,
        })
      ).checkoutUrl,
    changePlan: async (plan, requestId) =>
      (
        await call<{ plan: string; requestId: string }, SubscriptionMutationResponse>(
          'ChangePlan',
          { plan, requestId },
        )
      ).subscription,
    unlinkSubscription: async (requestId) =>
      (
        await call<{ requestId: string }, SubscriptionMutationResponse>('UnlinkSubscription', {
          requestId,
        })
      ).subscription,
    resumeSubscription: async (requestId) =>
      (
        await call<{ requestId: string }, SubscriptionMutationResponse>('ResumeSubscription', {
          requestId,
        })
      ).subscription,
    linkSubscription: (licenseKey) =>
      call<{ licenseKey: string }, LinkSubscriptionResponse>('LinkSubscription', { licenseKey }),
    createPortalSession: async () =>
      (await call<Record<string, never>, CreatePortalSessionResponse>('CreatePortalSession', {}))
        .portalUrl,
  }
}
