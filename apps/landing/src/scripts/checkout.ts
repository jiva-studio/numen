/**
 * The Numen Sync checkout page: which transaction it opens, the inline Paddle checkout of it, and the order summary
 * read from the events of that checkout.
 */
import { getInlineSettings, type Paddle, type PaddleEvent, type Theme } from './paddle.ts'
import { getSuccessUrl } from './syncBilling.ts'

const CHECKOUT_PAGE = '/sync/checkout/'
const TRANSACTION_PARAM = 'transaction'
const PAYMENT_LINK_PARAM = '_ptxn'
const CHECKOUT_EVENT_PREFIX = 'checkout.'

/**
 * Where the transaction of the page comes from: a website purchase names it in `transaction`, a purchase from the
 * app in `_ptxn`, which Paddle.js opens by itself.
 */
export type CheckoutSource =
  | { kind: 'transaction'; transactionId: string }
  | { kind: 'payment_link'; transactionId: string }
  | { kind: 'none' }

interface SummaryLine {
  label: string
  amount: string
}

/** The order of a checkout as Paddle reports it, with each amount written in the currency of the checkout. */
export interface CheckoutSummary {
  plan: string
  period: string
  lines: SummaryLine[]
  total: string
}

/** Returns the address of the checkout page of a website purchase. */
export function getCheckoutPagePath(transactionId: string): string {
  return `${CHECKOUT_PAGE}?${new URLSearchParams({ [TRANSACTION_PARAM]: transactionId }).toString()}`
}

/**
 * Replaces an address that carries a payment link with the checkout page of the same query, and hides the page so that
 * none of it paints. The Sync page runs the source of this function inline in its head, so it reads nothing outside it.
 */
export function forwardPaymentLink(
  location: Pick<Location, 'search' | 'replace'>,
  root: Pick<HTMLElement, 'hidden'>,
): void {
  if (!new URLSearchParams(location.search).get('_ptxn')?.startsWith('txn_')) return
  root.hidden = true
  location.replace(`/sync/checkout/${location.search}`)
}

/** Returns where the transaction of a checkout page address comes from. */
export function getCheckoutSource(search: string): CheckoutSource {
  const params = new URLSearchParams(search)
  const paymentLink = params.get(PAYMENT_LINK_PARAM)
  if (paymentLink?.startsWith('txn_')) return { kind: 'payment_link', transactionId: paymentLink }
  const transactionId = params.get(TRANSACTION_PARAM)
  return transactionId?.startsWith('txn_') ? { kind: 'transaction', transactionId } : { kind: 'none' }
}

/**
 * Opens the inline checkout of a website purchase, which returns to the page of the account server that shows the key.
 * A payment link is already open: Paddle.Initialize opened it.
 */
export function openCheckout(paddle: Paddle, source: CheckoutSource, serverUrl: string, theme: Theme): void {
  if (source.kind !== 'transaction') return
  paddle.Checkout.open({
    transactionId: source.transactionId,
    settings: getInlineSettings(theme, getSuccessUrl(serverUrl, source.transactionId)),
  })
}

/** Opens the checkout of the page again in the theme. */
export function reopenCheckout(paddle: Paddle, source: CheckoutSource, serverUrl: string, theme: Theme): void {
  if (source.kind === 'none') return
  paddle.Checkout.close()
  const successUrl = source.kind === 'transaction' ? getSuccessUrl(serverUrl, source.transactionId) : undefined
  paddle.Checkout.open({ transactionId: source.transactionId, settings: getInlineSettings(theme, successUrl) })
}

function readObject(value: unknown): Record<string, unknown> | undefined {
  return typeof value === 'object' && value !== null ? (value as Record<string, unknown>) : undefined
}

function readNumber(value: unknown): number | undefined {
  return typeof value === 'number' && Number.isFinite(value) ? value : undefined
}

function getPeriodText(cycle: Record<string, unknown> | undefined): string {
  const interval = cycle?.['interval']
  const frequency = readNumber(cycle?.['frequency']) ?? 1
  if (typeof interval !== 'string') return 'One payment'
  if (frequency === 1) return interval === 'day' ? 'Billed daily' : `Billed ${interval}ly`
  return `Billed every ${frequency} ${interval}s`
}

interface OrderTotals {
  subtotal: number
  discount: number
  tax: number
  total: number
}

function readTotals(value: unknown): OrderTotals | undefined {
  const totals = readObject(value)
  const subtotal = readNumber(totals?.['subtotal'])
  const tax = readNumber(totals?.['tax'])
  const total = readNumber(totals?.['total'])
  if (subtotal === undefined || tax === undefined || total === undefined) return undefined
  return { subtotal, discount: readNumber(totals?.['discount']) ?? 0, tax, total }
}

function getLines(totals: OrderTotals, format: (amount: number) => string): SummaryLine[] {
  const lines: SummaryLine[] = [{ label: 'Subtotal', amount: format(totals.subtotal) }]
  if (totals.discount > 0) lines.push({ label: 'Discount', amount: format(-totals.discount) })
  lines.push({ label: 'Tax', amount: format(totals.tax) })
  return lines
}

function readItem(data: Record<string, unknown> | undefined): { plan: string; period: string } | undefined {
  const items = data?.['items']
  const item = readObject(Array.isArray(items) ? items[0] : undefined)
  const plan = readObject(item?.['product'])?.['name']
  if (typeof plan !== 'string') return undefined
  return { plan, period: getPeriodText(readObject(item?.['billing_cycle'])) }
}

/**
 * Returns the order summary of a checkout event, or undefined for an event that carries no order. Every checkout event
 * of Paddle.js carries the totals of that moment: a new address, a discount or new items each change them.
 */
export function getCheckoutSummary(event: PaddleEvent): CheckoutSummary | undefined {
  if (!event.name?.startsWith(CHECKOUT_EVENT_PREFIX)) return undefined
  const data = readObject(event.data)
  const item = readItem(data)
  const currency = data?.['currency_code']
  const totals = readTotals(data?.['totals'])
  if (!item || typeof currency !== 'string' || !totals) return undefined

  const formatter = new Intl.NumberFormat('en-US', { style: 'currency', currency })
  const format = (amount: number): string => formatter.format(amount)
  return { ...item, lines: getLines(totals, format), total: format(totals.total) }
}

const STARTED_CHECKOUTS = 'numen-sync-checkouts'

type CheckoutStorage = Pick<Storage, 'getItem' | 'setItem'>

function readStartedCheckouts(getStorage: () => CheckoutStorage): Record<string, string> {
  try {
    const value: unknown = JSON.parse(getStorage().getItem(STARTED_CHECKOUTS) ?? '{}')
    return typeof value === 'object' && value !== null ? (value as Record<string, string>) : {}
  } catch {
    return {}
  }
}

function writeStartedCheckouts(getStorage: () => CheckoutStorage, checkouts: Record<string, string>): void {
  try {
    getStorage().setItem(STARTED_CHECKOUTS, JSON.stringify(checkouts))
  } catch {
    return
  }
}

/** Returns the transaction the tab started for the price and has not paid or lost, if any. */
export function readStartedCheckout(getStorage: () => CheckoutStorage, priceId: string): string | undefined {
  const transactionId = readStartedCheckouts(getStorage)[priceId]
  return transactionId?.startsWith('txn_') ? transactionId : undefined
}

/** Keeps the transaction the tab started for the price. */
export function writeStartedCheckout(getStorage: () => CheckoutStorage, priceId: string, transactionId: string): void {
  writeStartedCheckouts(getStorage, { ...readStartedCheckouts(getStorage), [priceId]: transactionId })
}

/** Forgets a transaction the tab started, once it is paid or Paddle cannot open it. */
export function forgetStartedCheckout(getStorage: () => CheckoutStorage, transactionId: string): void {
  const checkouts = readStartedCheckouts(getStorage)
  writeStartedCheckouts(
    getStorage,
    Object.fromEntries(Object.entries(checkouts).filter(([, started]) => started !== transactionId)),
  )
}
