/**
 * The subscription of Numen Account as the settings show it, read from the answers of the plugin: the plans with
 * their sizes and prices, and the state of the subscription with its date. A size is in GB, where 1 GB is 2^30 bytes,
 * and in MB below 0.05 GB; a price is "$4" or "4.50 CHF"; a date is "12 March 2027", empty for a time not read.
 */
import { WORDS } from '../words'

/**
 * A plan Numen Account sells, for one period: its id, its name, its storage, its usage as a multiple of the smallest
 * plan (0 when the server does not tell it), and its price for the period. `googlePlay` names it in Google Play, null
 * for a plan that is not sold there.
 */
export interface SubscriptionPlan {
  readonly id: string
  readonly name: string
  readonly size: string
  readonly quotaBytes: number
  readonly usageMultiple: number
  readonly isYearly: boolean
  readonly price: string
  readonly priceCents: number
  readonly googlePlay: { readonly productId: string; readonly basePlanId: string } | null
}

/**
 * The subscription of the identity in Numen Account: its plan, the date it renews or ends, the space used, and its
 * state. A cancelled one stays active until its date; one whose payment failed keeps syncing until the date; an
 * expired one leaves the vaults in the cloud read only, and so does one on hold, whose failed payment the store may still
 * charge; both dates are the day the cloud deletes the vaults. `store` is where it was bought, empty when the server did
 * not say.
 */
export interface Subscription {
  readonly planId: string
  readonly date: string
  readonly storage: string
  readonly state: 'active' | 'cancelled' | 'paymentFailed' | 'onHold' | 'expired'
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

const BYTES_IN_GB = 2 ** 30
const BYTES_IN_MB = 2 ** 20
const CENTS_IN_UNIT = 100
const SELLER_PREFIX = /^Numen /
const CURRENCY_SYMBOLS: Readonly<Partial<Record<string, string>>> = { USD: '$', EUR: '€', GBP: '£' }
const LONG_DATE = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric' })

function formatSize(bytes: number): string {
  if (bytes > 0 && bytes < 0.05 * BYTES_IN_GB) return `${Number((bytes / BYTES_IN_MB).toFixed(1))} MB`
  return `${Number((bytes / BYTES_IN_GB).toFixed(1))} GB`
}

function formatPrice(cents: number, currency: string): string {
  const units = cents / CENTS_IN_UNIT
  const amount = Number.isInteger(units) ? String(units) : units.toFixed(2)
  const symbol = CURRENCY_SYMBOLS[currency]
  return symbol === undefined ? `${amount} ${currency}` : `${symbol}${amount}`
}

function formatDate(time: string): string {
  const at = Date.parse(time)
  return Number.isNaN(at) ? '' : LONG_DATE.format(at)
}

function readGooglePlay(plan: ServedPlan): SubscriptionPlan['googlePlay'] {
  const product = plan.storeProducts?.find((one) => one.store === 'googlePlay')
  return product ? { productId: product.productId, basePlanId: product.basePlanId } : null
}

/** The plans for the settings, each with its price for its period. */
export function readPlans(plans: readonly ServedPlan[]): readonly SubscriptionPlan[] {
  return plans.map((one) => {
    const price = formatPrice(one.priceCents, one.currency)
    return {
      id: one.id,
      name: one.name.replace(SELLER_PREFIX, ''),
      size: formatSize(one.quotaBytes),
      quotaBytes: one.quotaBytes,
      usageMultiple: one.usageMultiple ?? 0,
      isYearly: one.period === 'year',
      price: one.period === 'year' ? WORDS.pricePerYear(price) : WORDS.pricePerMonth(price),
      priceCents: one.priceCents,
      googlePlay: readGooglePlay(one),
    }
  })
}

const readState = (served: ServedSubscription): Subscription['state'] | undefined => {
  if (served.phase === 'active') return served.isCanceled === true ? 'cancelled' : 'active'
  if (served.phase === 'grace') return 'paymentFailed'
  if (served.phase !== 'readOnly') return undefined
  return served.isPaymentFailed === true ? 'onHold' : 'expired'
}

const readDate = (served: ServedSubscription, state: Subscription['state']): string => {
  if (state === 'paymentFailed') return formatDate(served.writesEndAt)
  const isReadOnly = state === 'expired' || state === 'onHold'
  return formatDate(isReadOnly ? served.deleteAt : served.periodEndAt)
}

/** The subscription of the identity, or null with none to show: no identity, no plan bought, or one deleted. */
export function readSubscription(served: ServedSubscription): Subscription | null {
  const state = served.hasIdentity ? readState(served) : undefined
  if (state === undefined) return null
  return {
    planId: served.plan,
    date: readDate(served, state),
    storage: `${formatSize(served.usedBytes)} of ${formatSize(served.quotaBytes)}`,
    state,
    store: served.store ?? '',
  }
}

/** The choice of the account server; a phone with no identity has chosen nothing. */
export function readChoice(served: ServedSubscription): AccountChoice {
  return {
    isChosen: served.hasIdentity && served.isChosen === true,
    role: served.role === 'owner' || served.role === 'member' ? served.role : '',
  }
}
