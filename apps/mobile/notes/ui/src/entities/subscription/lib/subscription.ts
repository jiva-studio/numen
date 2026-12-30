/**
 * The subscription of Numen Account as the settings show it, read from the answers of the plugin: the plans, and
 * the state of the subscription with its date.
 */
import { getDateLocale } from '@numen/ui'

/**
 * A plan Numen Account sells, for one period: its id, its name, its storage, and its usage as a multiple of the
 * smallest plan (0 when the server does not tell it). `storeProduct` names it in the store of the phone, null for a plan
 * that is not sold there.
 */
export interface SubscriptionPlan {
  readonly id: string
  readonly name: string
  readonly quotaBytes: number
  readonly usageMultiple: number
  readonly isYearly: boolean
  readonly storeProduct: { readonly productId: string; readonly basePlanId: string } | null
}

/**
 * The subscription of the identity in Numen Account: its plan, the RFC 3339 time it renews or ends, the space
 * used, and its state. A cancelled one stays active until its date; one whose payment failed keeps syncing until the date; an
 * expired one leaves the vaults in the cloud read only, and so does one on hold, whose failed payment the store may still
 * charge; both dates are the day the cloud deletes the vaults. `isCanceled` is whether it does not renew, in any state.
 * `store` is where it was bought, empty when the server did not say.
 */
export interface Subscription {
  readonly planId: string
  readonly date: string
  readonly usedBytes: number
  readonly quotaBytes: number
  readonly state: 'active' | 'cancelled' | 'paymentFailed' | 'onHold' | 'expired'
  readonly isCanceled: boolean
  readonly store: ServedStore | ''
}

/**
 * Whether the person chose the account server on this phone for the identity, and the role of the identity in its
 * subscription: it pays (`owner`), it uses a key another pays (`member`), or neither.
 */
export interface AccountChoice {
  readonly isChosen: boolean
  readonly role: 'owner' | 'member' | ''
}

/** The answer of the subscription read: the subscription to show, if any, and the choice of the account server. */
export interface SubscriptionRead {
  readonly subscription: Subscription | null
  readonly choice: AccountChoice
}

/** Where a subscription is bought; `other` is a store Numen Account does not know. */
type ServedStore = 'website' | 'googlePlay' | 'appStore' | 'other'

/** A store a phone buys in. */
export type StoreName = Extract<ServedStore, 'googlePlay' | 'appStore'>

/** A plan as the plugin answers it: the price is for one period in cents of the currency. */
export interface ServedPlan {
  readonly id: string
  readonly name: string
  readonly quotaBytes: number
  readonly priceCents: number
  readonly currency: string
  readonly period: 'month' | 'year'
  readonly usageMultiple?: number
  readonly storeProducts?: readonly {
    readonly store: ServedStore
    readonly productId: string
    readonly basePlanId: string
  }[]
}

/** The subscription as the plugin answers it; a time is RFC 3339. */
export interface ServedSubscription {
  readonly hasIdentity: boolean
  readonly phase: 'none' | 'active' | 'grace' | 'readOnly' | 'deleted' | ''
  readonly periodEndAt: string
  readonly writesEndAt: string
  readonly deleteAt: string
  readonly plan: string
  readonly quotaBytes: number
  readonly usedBytes: number
  readonly isCanceled?: boolean | undefined
  readonly isChosen?: boolean | undefined
  readonly role?: string | undefined
  readonly store?: ServedStore | undefined
  readonly isPaymentFailed?: boolean | undefined
}

const SELLER_PREFIX = /^Numen /

/** A time as "12/03/2027", empty for a time not read. */
export function formatSubscriptionDate(time: string): string {
  const at = Date.parse(time)
  if (Number.isNaN(at)) return ''
  return new Intl.DateTimeFormat(getDateLocale(), { day: '2-digit', month: '2-digit', year: 'numeric' }).format(at)
}

function readStoreProduct(plan: ServedPlan, storeName: StoreName): SubscriptionPlan['storeProduct'] {
  const product = plan.storeProducts?.find((one) => one.store === storeName)
  return product ? { productId: product.productId, basePlanId: product.basePlanId } : null
}

/** The plans for the settings, each with its product in the store of the phone. */
export function readPlans(plans: readonly ServedPlan[], storeName: StoreName): readonly SubscriptionPlan[] {
  return plans.map((one) => ({
    id: one.id,
    name: one.name.replace(SELLER_PREFIX, ''),
    quotaBytes: one.quotaBytes,
    usageMultiple: one.usageMultiple ?? 0,
    isYearly: one.period === 'year',
    storeProduct: readStoreProduct(one, storeName),
  }))
}

const readState = (served: ServedSubscription): Subscription['state'] | undefined => {
  if (served.phase === 'active') return served.isCanceled === true ? 'cancelled' : 'active'
  if (served.phase === 'grace') return 'paymentFailed'
  if (served.phase !== 'readOnly') return undefined
  return served.isPaymentFailed === true ? 'onHold' : 'expired'
}

const readDate = (served: ServedSubscription, state: Subscription['state']): string => {
  if (state === 'paymentFailed') return served.writesEndAt
  const isReadOnly = state === 'expired' || state === 'onHold'
  return isReadOnly ? served.deleteAt : served.periodEndAt
}

/** The subscription of the identity, or null with none to show: no identity, no plan bought, or one deleted. */
export function readSubscription(served: ServedSubscription): Subscription | null {
  const state = served.hasIdentity ? readState(served) : undefined
  if (state === undefined) return null
  return {
    planId: served.plan,
    date: readDate(served, state),
    usedBytes: served.usedBytes,
    quotaBytes: served.quotaBytes,
    state,
    isCanceled: served.isCanceled === true,
    store: served.store ?? '',
  }
}

/** Whether the subscription is charged again: it renews, or its store still tries to collect a failed payment. */
export function isChargedAgain(subscription: Subscription): boolean {
  return !subscription.isCanceled && subscription.state !== 'expired'
}

/** The choice of the account server; a phone with no identity has chosen nothing. */
export function readChoice(served: ServedSubscription): AccountChoice {
  return {
    isChosen: served.hasIdentity && served.isChosen === true,
    role: served.role === 'owner' || served.role === 'member' ? served.role : '',
  }
}
