/** The two billing calls the site makes to the account server, and the text the person reads for each refusal. */

/** The refusals the server names, and `network` and `unexpected` for an answer the page did not get or cannot read. */
export type BillingError =
  | 'unknown_price'
  | 'bad_request'
  | 'origin'
  | 'rate_limited'
  | 'unavailable'
  | 'already_linked'
  | 'not_found'
  | 'network'
  | 'unexpected'

export type BillingResult =
  { ok: true; value: string } | { ok: false; error: BillingError; retryAfterSeconds?: number }

const SERVER_ERRORS: ReadonlySet<string> = new Set([
  'unknown_price',
  'bad_request',
  'origin',
  'rate_limited',
  'unavailable',
  'already_linked',
  'not_found',
])

/** Asks the account server for a Paddle transaction of the price; the value is its transaction id. */
export function startCheckout(serverUrl: string, priceId: string): Promise<BillingResult> {
  return sendBillingRequest(serverUrl, '/billing/checkout', { price_id: priceId }, 'transaction_id')
}

/** Asks the account server for a new license key of the subscription the transaction bought; the value is the key. */
export function recoverKey(serverUrl: string, transactionId: string): Promise<BillingResult> {
  return sendBillingRequest(
    serverUrl,
    '/billing/key/recover',
    { transaction_id: transactionId },
    'license_key',
  )
}

/** Returns the page of the account server that shows the license key once the transaction is paid. */
export function getSuccessUrl(serverUrl: string, transactionId: string): string {
  const url = new URL('/billing/done', serverUrl)
  url.searchParams.set('transaction_id', transactionId)
  return url.href
}

async function sendBillingRequest(
  serverUrl: string,
  path: string,
  body: object,
  field: string,
): Promise<BillingResult> {
  let response: Response
  try {
    response = await fetch(new URL(path, serverUrl), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
  } catch {
    return { ok: false, error: 'network' }
  }
  const answer: unknown = await response.json().catch(() => undefined)
  if (response.ok) {
    const value = readField(answer, field)
    return value ? { ok: true, value } : { ok: false, error: 'unexpected' }
  }
  const code = readField(answer, 'error')
  const error = code && SERVER_ERRORS.has(code) ? (code as BillingError) : 'unexpected'
  const retryAfterSeconds = Number(response.headers.get('Retry-After'))
  return retryAfterSeconds > 0 ? { ok: false, error, retryAfterSeconds } : { ok: false, error }
}

function readField(answer: unknown, field: string): string | undefined {
  if (typeof answer !== 'object' || answer === null) return undefined
  const value = (answer as Record<string, unknown>)[field]
  return typeof value === 'string' && value !== '' ? value : undefined
}

function getRetryText(retryAfterSeconds: number | undefined): string {
  if (!retryAfterSeconds) return 'Try again later.'
  const minutes = Math.ceil(retryAfterSeconds / 60)
  return minutes === 1 ? 'Try again in a minute.' : `Try again in ${minutes} minutes.`
}

/** Returns the text shown under Subscribe when the checkout does not open. */
export function getCheckoutErrorText(result: {
  error: BillingError
  retryAfterSeconds?: number
}): string {
  switch (result.error) {
    case 'unknown_price':
    case 'bad_request':
      return 'This plan cannot be bought at the moment. Reload the page and try again.'
    case 'rate_limited':
      return `Too many checkouts were started from your network. ${getRetryText(result.retryAfterSeconds)}`
    case 'unavailable':
      return 'The payment service did not answer. Try again in a few minutes.'
    case 'network':
      return 'The Numen Sync server could not be reached. Check your connection and try again.'
    default:
      return 'The checkout could not be started. Try again later or write to support.'
  }
}

/** Returns the text shown on the lost key page when no new key is issued. */
export function getRecoverErrorText(result: {
  error: BillingError
  retryAfterSeconds?: number
}): string {
  switch (result.error) {
    case 'already_linked':
      return 'This subscription is already linked to a Numen Identity, so you do not need a key. Open the Numen app with that Identity to use Numen Sync.'
    case 'not_found':
      return 'No website purchase with this transaction ID can get a new key. Check the ID in the receipt from Paddle. A new payment can take a minute to arrive.'
    case 'bad_request':
      return 'Enter the transaction ID from the receipt. It starts with txn_.'
    case 'rate_limited':
      return `Too many attempts from your network. ${getRetryText(result.retryAfterSeconds)}`
    case 'unavailable':
      return 'The payment service did not answer. Try again in a few minutes.'
    case 'network':
      return 'The Numen Sync server could not be reached. Check your connection and try again.'
    default:
      return 'No new key could be issued. Try again later or write to support.'
  }
}
