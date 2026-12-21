/**
 * The subscription of Numen Account as the settings show it, read from the answers of the plugin: the plans with
 * their sizes and prices, the saving of a year, and the state of the subscription with its date.
 */
import type { Subscription, SubscriptionPlan } from './settings'
import { WORDS } from '../words'

/** A plan as the plugin answers it: the price is for one period in cents of the currency. */
export interface ServedPlan {
  readonly id: string
  readonly quotaBytes: number
  readonly priceCents: number
  readonly currency: string
  readonly period: 'month' | 'year'
}

/** The subscription as the plugin answers it; a time is RFC 3339. */
export interface ServedSubscription {
  readonly hasIdentity: boolean
  readonly phase: 'none' | 'active' | 'grace' | 'readOnly' | 'deleted' | ''
  readonly actions?: readonly string[] | undefined
  readonly periodEndAt: string
  readonly writesEndAt: string
  readonly deleteAt: string
  readonly plan: string
  readonly quotaBytes: number
  readonly usedBytes: number
  readonly isCanceled?: boolean | undefined
}

const BYTES_IN_GB = 2 ** 30
const BYTES_IN_MB = 2 ** 20
const CENTS_IN_UNIT = 100
const MONTHS_IN_YEAR = 12
const CURRENCY_SYMBOLS: Readonly<Partial<Record<string, string>>> = { USD: '$', EUR: '€', GBP: '£' }
const LONG_DATE = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric' })

/** The size in GB, where 1 GB is 2^30 bytes, such as "10 GB"; below 0.05 GB in MB. */
export function formatSize(bytes: number): string {
  if (bytes > 0 && bytes < 0.05 * BYTES_IN_GB) return `${Number((bytes / BYTES_IN_MB).toFixed(1))} MB`
  return `${Number((bytes / BYTES_IN_GB).toFixed(1))} GB`
}

/** The price such as "$4" or "4.50 CHF". */
export function formatPrice(cents: number, currency: string): string {
  const units = cents / CENTS_IN_UNIT
  const amount = Number.isInteger(units) ? String(units) : units.toFixed(2)
  const symbol = CURRENCY_SYMBOLS[currency]
  return symbol === undefined ? `${amount} ${currency}` : `${symbol}${amount}`
}

/** The day of a time, such as "12 March 2027"; empty for a time that cannot be read. */
export function formatDate(time: string): string {
  const at = Date.parse(time)
  return Number.isNaN(at) ? '' : LONG_DATE.format(at)
}

/** The plans for the settings, each with its price for its period. */
export function readPlans(plans: readonly ServedPlan[]): readonly SubscriptionPlan[] {
  return plans.map((one) => {
    const price = formatPrice(one.priceCents, one.currency)
    return {
      id: one.id,
      size: formatSize(one.quotaBytes),
      quotaBytes: one.quotaBytes,
      isYearly: one.period === 'year',
      price: one.period === 'year' ? WORDS.pricePerYear(price) : WORDS.pricePerMonth(price),
      priceCents: one.priceCents,
    }
  })
}

/**
 * How much a year costs less than twelve months, such as "Save 20%": the smallest saving of a size, in whole percent.
 * Empty unless every size is sold by the month and by the year and every size saves.
 */
export function getSavingText(plans: readonly SubscriptionPlan[]): string {
  const sizes = [...new Set(plans.map((plan) => plan.quotaBytes))]
  const shares = sizes.map((quotaBytes) => {
    const month = plans.find((plan) => plan.quotaBytes === quotaBytes && !plan.isYearly)
    const year = plans.find((plan) => plan.quotaBytes === quotaBytes && plan.isYearly)
    if (month === undefined || year === undefined || month.priceCents === 0) return 0
    return Math.round((1 - year.priceCents / (MONTHS_IN_YEAR * month.priceCents)) * 100)
  })
  const saving = Math.min(...shares)
  return sizes.length > 0 && saving > 0 ? WORDS.saveShare(saving) : ''
}

const readState = (served: ServedSubscription): Subscription['state'] | undefined => {
  if (served.phase === 'active') return served.isCanceled === true ? 'cancelled' : 'active'
  if (served.phase === 'grace') return 'paymentFailed'
  return served.phase === 'readOnly' ? 'expired' : undefined
}

const readDate = (served: ServedSubscription, state: Subscription['state']): string => {
  if (state === 'paymentFailed') return formatDate(served.writesEndAt)
  return formatDate(state === 'expired' ? served.deleteAt : served.periodEndAt)
}

/** The subscription of the identity, or null with none to show: no identity, no plan bought, or one deleted. */
export function readSubscription(served: ServedSubscription): Subscription | null {
  const state = served.hasIdentity ? readState(served) : undefined
  if (state === undefined) return null
  const actions = served.actions ?? []
  return {
    planId: served.plan,
    date: readDate(served, state),
    storage: `${formatSize(served.usedBytes)} of ${formatSize(served.quotaBytes)}`,
    state,
    canResume: actions.includes('resume'),
    canChangePlan: actions.includes('changePlan'),
  }
}
