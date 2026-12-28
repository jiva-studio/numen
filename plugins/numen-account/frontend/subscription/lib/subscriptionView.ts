import { getLanguage } from '@numen/ui'
import { t } from '../../lib/t'

export type SubscriptionPhase = 'none' | 'active' | 'grace' | 'readOnly' | 'deleted'

/**
 * unreachable is an account server that did not answer; failed is a read that the server or the backend refused, whose
 * reason the account keeps.
 */
export type SubscriptionStatus = 'loading' | 'ready' | 'unreachable' | 'failed' | 'noIdentity'

/** What the card says: the badge and the text under the title. */
export interface SubscriptionView {
  readonly badge: string
  readonly text: string
  readonly tone: 'neutral' | 'positive' | 'warning'
}

/** The times of the subscription as the server sent them, RFC 3339 or empty. */
export interface SubscriptionDates {
  readonly periodEnd: string
  readonly writesEnd: string
  readonly deleteAt: string
}

/** How often a plan bills. */
export type BillingPeriod = 'month' | 'year'

/** The plan picked in "Choose a plan" by its period and its name, such as "Plus"; the name is empty before a pick. */
export interface PlanPick {
  readonly period: BillingPeriod
  readonly name: string
}

/** The pick "Choose a plan" opens with: by the month, with no name, so the dialog picks the plan the server recommends. */
export const START_PICK: PlanPick = { period: 'month', name: '' }

/**
 * A plan the person can buy or move to: its period, its name such as "Plus", its storage such as "20 GB", its price for a
 * month such as "$10" and the price of its period such as "$120". The prices are empty for a plan with no price.
 */
export interface PlanOffer {
  readonly isChargedNow?: boolean
  readonly isRecommended?: boolean
  readonly usageMultiple?: number
  readonly id: string
  readonly period: BillingPeriod
  readonly name: string
  readonly size: string
  readonly price: string
  readonly periodPrice: string
}

/**
 * What the card shows; the server address and the plan name are empty when the client does not know them. failure is
 * the reason of a failed read. isPaymentFailed is a failed payment that the store may still charge.
 */
interface SubscriptionSnapshot {
  readonly status: SubscriptionStatus
  readonly phase: SubscriptionPhase | ''
  readonly dates: SubscriptionDates
  readonly isInGooglePlay?: boolean | undefined
  readonly isPaymentFailed?: boolean | undefined
  readonly server?: string | undefined
  readonly failure?: string | undefined
}

function formatDate(time: string): string {
  const at = Date.parse(time)
  if (Number.isNaN(at)) return ''
  return new Intl.DateTimeFormat(getLanguage(), {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
  }).format(at)
}

const getGraceText = (snapshot: SubscriptionSnapshot): string => {
  const date = formatDate(snapshot.dates.writesEnd)
  return snapshot.isInGooglePlay === true
    ? t('payment.failedGooglePlay', { date })
    : t('payment.failed', { date })
}

const getReadOnlyText = (snapshot: SubscriptionSnapshot): string => {
  const date = formatDate(snapshot.dates.deleteAt)
  return snapshot.isPaymentFailed === true
    ? t('payment.failedReadOnly', { date })
    : t('payment.readOnly', { date })
}

const getPhaseView = (
  phase: SubscriptionPhase,
  snapshot: SubscriptionSnapshot,
): SubscriptionView => {
  switch (phase) {
    case 'none':
      return { badge: '', text: t('subscription.none'), tone: 'neutral' }
    case 'active':
      return { badge: '', text: '', tone: 'positive' }
    case 'grace':
      return { badge: '', text: getGraceText(snapshot), tone: 'warning' }
    case 'readOnly':
      return { badge: '', text: getReadOnlyText(snapshot), tone: 'warning' }
    case 'deleted':
      return { badge: '', text: t('subscription.deleted'), tone: 'warning' }
  }
}

/**
 * The badge and the text of the card for what the server told. The badge is empty, because the text or the plans say the
 * state; the summary adds the badge of a subscription that does not renew.
 */
export function getSubscriptionView(snapshot: SubscriptionSnapshot): SubscriptionView {
  const reason = snapshot.failure ?? ''
  switch (snapshot.status) {
    case 'loading':
      return { badge: '', text: t('subscription.loading'), tone: 'neutral' }
    case 'unreachable':
      return {
        badge: '',
        text: t('server.away'),
        tone: 'warning',
      }
    case 'failed':
      return {
        badge: '',
        text:
          reason === '' ? t('subscription.notRead') : t('subscription.notReadReason', { reason }),
        tone: 'warning',
      }
    case 'noIdentity':
      return { badge: '', text: t('subscription.noIdentity'), tone: 'neutral' }
    case 'ready':
      return snapshot.phase === ''
        ? { badge: '', text: '', tone: 'neutral' }
        : getPhaseView(snapshot.phase, snapshot)
  }
}

/** The row of an active subscription with the end of the paid period, such as "Renews" and "November 23, 2026". */
export interface Validity {
  readonly label: string
  readonly date: string
}

/** Whether the subscription does not renew, and whether the owner of a license key pays it. */
export interface Renewal {
  readonly isCanceled?: boolean | undefined
  readonly isKeyMember?: boolean | undefined
}

/**
 * The end of the paid period, such as "November 23, 2026"; it is the day a subscription paid by the owner of a
 * license key is active until, the day a subscription that does not renew ends, and the date is empty when the time
 * is empty or unreadable.
 */
export function getValidity(dates: SubscriptionDates, renewal: Renewal): Validity {
  const date = formatDate(dates.periodEnd)
  if (renewal.isKeyMember === true) return { label: t('renewal.activeUntil'), date }
  if (renewal.isCanceled === true) {
    return { label: t('renewal.ends'), date: t('renewal.endsDate', { date }) }
  }
  return { label: t('renewal.renews'), date }
}

/** The plan row of an ended subscription, such as "Max, $20 / month, billed yearly — ended December 10, 2026". */
export const getEndedPlanLine = (plan: string, dates: SubscriptionDates): string => {
  const date = formatDate(dates.periodEnd)
  return date === '' ? t('plan.ended', { plan }) : t('plan.endedOn', { plan, date })
}

/** A plan to show, as the server lists it; the price is for its period. */
export interface PlanSize {
  readonly isChargedNow?: boolean
  readonly isRecommended?: boolean
  readonly usageMultiple?: number
  readonly id: string
  readonly name: string
  readonly quotaBytes: number
  readonly priceCents: number
  readonly currency: string
  readonly period: BillingPeriod
}

const BYTES_IN_KB = 2 ** 10
const BYTES_IN_MB = 2 ** 20
const KB_IN_MB = BYTES_IN_MB / BYTES_IN_KB
const BYTES_IN_GB = 2 ** 30
const MIN_BYTES_IN_GB = 0.05 * BYTES_IN_GB
const CENTS_IN_UNIT = 100
const MONTHS_IN_YEAR = 12
const CURRENCY_SYMBOLS: Readonly<Record<string, string>> = { USD: '$', EUR: '€', GBP: '£' }

const roundFigure = (bytes: number, unit: number): number => Number((bytes / unit).toFixed(1))

/**
 * The size in GB, where 1 GB is 2^30 bytes, such as "10 GB" or "1.5 GB"; below 0.05 GB it is in MB, such as
 * "25 MB", and below 1 MB in KB.
 */
export function formatSize(bytes: number): string {
  const kilobytes = roundFigure(bytes, BYTES_IN_KB)
  if (bytes > 0 && kilobytes < KB_IN_MB) return t('size.kilobytes', { size: kilobytes })
  if (bytes > 0 && bytes < MIN_BYTES_IN_GB) {
    return t('size.megabytes', { size: roundFigure(bytes, BYTES_IN_MB) })
  }
  return t('size.gigabytes', { size: roundFigure(bytes, BYTES_IN_GB) })
}

function formatPrice(cents: number, currency: string): string {
  if (cents === 0) return ''
  const units = cents / CENTS_IN_UNIT
  const amount = new Intl.NumberFormat(getLanguage(), {
    minimumFractionDigits: Number.isInteger(units) ? 0 : 2,
    useGrouping: false,
  }).format(units)
  const symbol = CURRENCY_SYMBOLS[currency]
  return symbol === undefined ? `${amount} ${currency}` : `${symbol}${amount}`
}

const SELLER_PREFIX = /^Numen /

const getPlanTitle = (name: string): string => name.replace(SELLER_PREFIX, '')

const getMonthCents = (plan: PlanSize): number =>
  plan.period === 'year' ? Math.round(plan.priceCents / MONTHS_IN_YEAR) : plan.priceCents

/** The plan to offer: its name, its size, its price for a month, the price of a year spread over its twelve months, and the price of its period. */
export function getPlanOffer(plan: PlanSize): PlanOffer {
  return {
    ...(plan.isChargedNow === undefined ? {} : { isChargedNow: plan.isChargedNow }),
    ...(plan.isRecommended === true ? { isRecommended: true } : {}),
    ...(plan.usageMultiple === undefined ? {} : { usageMultiple: plan.usageMultiple }),
    id: plan.id,
    period: plan.period,
    name: getPlanTitle(plan.name),
    size: formatSize(plan.quotaBytes),
    price: formatPrice(getMonthCents(plan), plan.currency),
    periodPrice: formatPrice(plan.priceCents, plan.currency),
  }
}

/**
 * The plan row of the card: the name, the price for a month and how often it is billed, such as
 * "Plus, $10 / month, billed yearly". A plan with no price shows only its name. A plan bought in Google Play leaves out
 * the price, because Google may have charged another sum in another currency.
 */
export function getPlanLine(plan: PlanSize, isInGooglePlay = false): string {
  const price = formatPrice(getMonthCents(plan), plan.currency)
  const name = getPlanTitle(plan.name)
  if (price === '') return name
  const billed = plan.period === 'year' ? t('plan.billedYearly') : t('plan.billedMonthly')
  const cost = t('plan.pricePerMonth', { price })
  return (isInGooglePlay ? [name, billed] : [name, cost, billed]).join(', ')
}

/**
 * How much a year costs less when it is paid at once, such as "Save 20%", or "Save up to 20%" when the plans save
 * different shares, in whole percent. Empty unless every size is sold by the month and by the year and every size saves.
 */
export function getSavingText(plans: readonly PlanSize[]): string {
  const sizes = new Set(plans.map((plan) => plan.quotaBytes))
  const shares = [...sizes].map((quotaBytes) => {
    const month = plans.find((plan) => plan.quotaBytes === quotaBytes && plan.period === 'month')
    const year = plans.find((plan) => plan.quotaBytes === quotaBytes && plan.period === 'year')
    if (month === undefined || year === undefined || month.priceCents === 0) return 0
    return Math.round((1 - year.priceCents / (MONTHS_IN_YEAR * month.priceCents)) * 100)
  })
  const least = Math.min(...shares)
  const most = Math.max(...shares)
  if (shares.length === 0 || least <= 0) return ''
  return least === most
    ? t('period.save', { percent: most })
    : t('period.saveUpTo', { percent: most })
}

/** The space in use against the quota, such as "2 GB of 100 GB". It may be above the quota. */
export function getUsageText(usedBytes: number, quotaBytes: number): string {
  return t('storage.usage', { used: formatSize(usedBytes), total: formatSize(quotaBytes) })
}

/** The share of the quota in use as a whole percent from 0 to 100; 100 where the space in use is above the quota. */
export function getUsagePercent(usedBytes: number, quotaBytes: number): number {
  if (quotaBytes <= 0) return 0
  return Math.min(100, Math.round((usedBytes / quotaBytes) * 100))
}

/** What a yearly plan charges for its year, such as "billed $96 yearly"; empty for a monthly plan or no price. */
export function getBilledText(offer: PlanOffer): string {
  return offer.period === 'year' && offer.periodPrice !== ''
    ? t('plan.billedYearlyPrice', { price: offer.periodPrice })
    : ''
}

/**
 * A plan to choose: its name, its price for a month and, for a yearly plan, the price of the year, such as
 * "Plus, $10 / month, billed $120 yearly". A plan with no price shows only its name.
 */
export function getOfferLine(offer: PlanOffer): string {
  return [
    offer.name,
    offer.price === '' ? '' : t('plan.pricePerMonth', { price: offer.price }),
    getBilledText(offer),
  ]
    .filter((part) => part !== '')
    .join(', ')
}

/** The plan by its name and its period, such as "Plus yearly". */
export const getOfferName = ({ name, period }: PlanOffer): string =>
  period === 'year' ? t('plan.nameYearly', { name }) : t('plan.nameMonthly', { name })

/** Whether the plans are sold by the month and by the year, so the person chooses the period. */
export const hasBothPeriods = (offers: readonly PlanOffer[]): boolean =>
  offers.some((offer) => offer.period === 'month') &&
  offers.some((offer) => offer.period === 'year')

/** The period a plan picker starts on: the period of the current plan, or a month. */
export const getStartPeriod = (offers: readonly PlanOffer[], currentId: string): BillingPeriod =>
  offers.find((offer) => offer.id === currentId)?.period ?? 'month'

/** The plans a picker shows for the period chosen in its switch; every plan when it has no switch. */
export const getShownOffers = (
  offers: readonly PlanOffer[],
  period: string,
): readonly PlanOffer[] =>
  hasBothPeriods(offers) ? offers.filter((offer) => offer.period === period) : offers
