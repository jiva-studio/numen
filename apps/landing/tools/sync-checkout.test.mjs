/**
 * How the Numen Sync checkout page finds its transaction, opens the inline Paddle checkout of it, and reads the order
 * summary from the checkout events. Paddle.js is replaced by a stand-in that keeps what the page asked of it.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  getCheckoutPagePath,
  getCheckoutSource,
  getCheckoutSummary,
  forwardPaymentLink,
  forgetStartedCheckout,
  openCheckout,
  readStartedCheckout,
  reopenCheckout,
  writeStartedCheckout,
} from '../src/scripts/checkout.ts'
import { CHECKOUT_FRAME, initializePaddle } from '../src/scripts/paddle.ts'

/** A Paddle.js stand-in, in the shape of Paddle.js, that keeps the environment, the initialization and the checkouts opened. */
class PaddleStandIn {
  calls = { environment: [], initialize: [], open: [] }
  Environment = { set: (environment) => this.calls.environment.push(environment) }
  Initialize = (options) => this.calls.initialize.push(options)
  Checkout = {
    open: (options) => this.calls.open.push(options),
    close: () => this.calls.open.push('close'),
  }
}

/** Keeps the events a checkout reports. */
function createEventLog() {
  const events = []
  const onEvent = (event) => events.push(event)
  return { events, onEvent }
}

/** Returns a checkout event of the shape Paddle.js documents, for one item of a Numen Sync price. */
function createEvent(name, { product, interval, totals, currency = 'USD' }) {
  return {
    name,
    data: {
      id: 'che_01abc',
      transaction_id: 'txn_01abc',
      status: 'draft',
      currency_code: currency,
      items: [
        {
          price_id: 'pri_01m9jscyfq67wjz8s1h2hqgsfy',
          price_name: interval === 'year' ? 'Yearly' : 'Monthly',
          product: { id: 'pro_01abc', name: product },
          billing_cycle: { interval, frequency: 1 },
          quantity: 1,
          totals,
        },
      ],
      totals: { ...totals, credit: 0, balance: totals.total },
    },
  }
}

test('Subscribe leads to the checkout page of the transaction', () => {
  assert.equal(getCheckoutPagePath('txn_01abc'), '/sync/checkout/?transaction=txn_01abc')
  assert.deepEqual(getCheckoutSource('?transaction=txn_01abc'), {
    kind: 'transaction',
    transactionId: 'txn_01abc',
  })
})

/** A browser address stand-in that keeps the addresses the page is replaced with. */
function createAddress(search) {
  const replaced = []
  return { replaced, location: { search, replace: (address) => replaced.push(address) } }
}

test('a payment link from the app is forwarded to the checkout page with its query before the Sync page paints', () => {
  const forward = new Function('location', 'root', `(${forwardPaymentLink.toString()})(location, root)`)
  const { replaced, location } = createAddress('?_ptxn=txn_01abc')
  const root = { hidden: false }

  forward(location, root)

  assert.deepEqual(replaced, ['/sync/checkout/?_ptxn=txn_01abc'])
  assert.equal(root.hidden, true)
  assert.deepEqual(getCheckoutSource('?_ptxn=txn_01abc'), { kind: 'payment_link', transactionId: 'txn_01abc' })
})

test('the Sync page without a payment link stays and shows', () => {
  for (const search of ['', '?_ptxn=https://example.com', '?transaction=txn_01abc']) {
    const { replaced, location } = createAddress(search)
    const root = { hidden: false }

    forwardPaymentLink(location, root)

    assert.deepEqual(replaced, [])
    assert.equal(root.hidden, false)
  }
})

test('a page address without a transaction opens no checkout', () => {
  const paddle = new PaddleStandIn()

  for (const search of ['', '?transaction=', '?transaction=pri_01abc']) {
    const source = getCheckoutSource(search)
    assert.deepEqual(source, { kind: 'none' })
    openCheckout(paddle, source, 'https://account.numen.md', 'light')
  }

  assert.deepEqual(paddle.calls.open, [])
})

test('Paddle.js opens every checkout of the page inline, in the theme of the site', () => {
  const paddle = new PaddleStandIn()
  const { onEvent } = createEventLog()

  initializePaddle(paddle, { environment: 'sandbox', token: 'test_0123', theme: 'dark', onEvent })

  assert.deepEqual(paddle.calls.environment, ['sandbox'])
  assert.equal(paddle.calls.initialize.length, 1)
  const [options] = paddle.calls.initialize
  assert.equal(options.token, 'test_0123')
  assert.equal(options.eventCallback, onEvent)
  assert.equal(options.checkout.settings.displayMode, 'inline')
  assert.equal(options.checkout.settings.variant, 'one-page')
  assert.equal(options.checkout.settings.theme, 'dark')
  assert.equal(options.checkout.settings.frameTarget, CHECKOUT_FRAME)
  assert.equal(options.checkout.settings.successUrl, undefined)
})

test('a live page leaves the environment of Paddle.js as it is', () => {
  const paddle = new PaddleStandIn()

  initializePaddle(paddle, { environment: 'production', token: 'live_0123', theme: 'light', onEvent: createEventLog().onEvent })

  assert.deepEqual(paddle.calls.environment, [])
})

test('a website purchase opens inline and returns to the page of the sync server that shows the key', () => {
  const paddle = new PaddleStandIn()

  openCheckout(paddle, getCheckoutSource('?transaction=txn_01abc'), 'https://account.numen.md', 'light')

  assert.equal(paddle.calls.open.length, 1)
  const [options] = paddle.calls.open
  assert.equal(options.transactionId, 'txn_01abc')
  assert.equal(options.settings.displayMode, 'inline')
  assert.equal(options.settings.theme, 'light')
  assert.equal(options.settings.frameTarget, CHECKOUT_FRAME)
  assert.equal(options.settings.successUrl, 'https://account.numen.md/billing/done?transaction_id=txn_01abc')
})

test('a payment link is left to Paddle.js, which opens it on initialization', () => {
  const paddle = new PaddleStandIn()

  openCheckout(paddle, getCheckoutSource('?_ptxn=txn_01abc'), 'https://account.numen.md', 'light')

  assert.deepEqual(paddle.calls.open, [])
})

test('a checkout opens again in the theme the site switches to, a website purchase still returning to its key', () => {
  const paddle = new PaddleStandIn()

  reopenCheckout(paddle, getCheckoutSource('?transaction=txn_01abc'), 'https://account.numen.md', 'dark')
  reopenCheckout(paddle, getCheckoutSource('?_ptxn=txn_01def'), 'https://account.numen.md', 'dark')
  reopenCheckout(paddle, getCheckoutSource(''), 'https://account.numen.md', 'dark')

  const [closeFirst, website, closeSecond, paymentLink] = paddle.calls.open
  assert.equal(paddle.calls.open.length, 4)
  assert.equal(closeFirst, 'close')
  assert.equal(closeSecond, 'close')
  assert.equal(website.transactionId, 'txn_01abc')
  assert.equal(website.settings.theme, 'dark')
  assert.equal(website.settings.successUrl, 'https://account.numen.md/billing/done?transaction_id=txn_01abc')
  assert.equal(paymentLink.transactionId, 'txn_01def')
  assert.equal(paymentLink.settings.theme, 'dark')
  assert.equal(paymentLink.settings.successUrl, undefined)
})

test('the order summary shows the plan, its period and the totals Paddle reports', () => {
  const event = createEvent('checkout.loaded', {
    product: 'Numen Sync 100 GB',
    interval: 'month',
    totals: { subtotal: 10, discount: 0, tax: 0, total: 10 },
  })

  assert.deepEqual(getCheckoutSummary(event), {
    plan: 'Numen Sync 100 GB',
    period: 'Billed monthly',
    lines: [
      { label: 'Subtotal', amount: '$10.00' },
      { label: 'Tax', amount: '$0.00' },
    ],
    total: '$10.00',
  })
})

test('the summary follows the tax and discount of an updated checkout in its currency', () => {
  const event = createEvent('checkout.updated', {
    product: 'Numen Sync 250 GB',
    interval: 'year',
    currency: 'EUR',
    totals: { subtotal: 144, discount: 14.4, tax: 24.62, total: 154.22 },
  })

  assert.deepEqual(getCheckoutSummary(event), {
    plan: 'Numen Sync 250 GB',
    period: 'Billed yearly',
    lines: [
      { label: 'Subtotal', amount: '€144.00' },
      { label: 'Discount', amount: '-€14.40' },
      { label: 'Tax', amount: '€24.62' },
    ],
    total: '€154.22',
  })
})

test('a new address or discount in the checkout refreshes the summary', () => {
  const totals = { subtotal: 10, discount: 1, tax: 1.71, total: 10.71 }

  for (const name of ['checkout.customer.updated', 'checkout.discount.applied', 'checkout.discount.removed']) {
    const summary = getCheckoutSummary(createEvent(name, { product: 'Numen Sync 100 GB', interval: 'month', totals }))
    assert.equal(summary?.total, '$10.71', name)
  }
})

test('an event without an order changes no summary', () => {
  const loaded = createEvent('checkout.loaded', {
    product: 'Numen Sync 10 GB',
    interval: 'month',
    totals: { subtotal: 5, discount: 0, tax: 0, total: 5 },
  })

  assert.equal(getCheckoutSummary({ ...loaded, name: 'items.updated' }), undefined)
  assert.equal(getCheckoutSummary({ name: 'checkout.loaded', data: { items: [] } }), undefined)
  assert.equal(getCheckoutSummary({ name: 'checkout.loaded' }), undefined)
  assert.equal(getCheckoutSummary({}), undefined)
})

/** A sessionStorage stand-in. */
function createStorage() {
  const values = new Map()
  return { getItem: (key) => values.get(key) ?? null, setItem: (key, value) => values.set(key, String(value)) }
}

test('a tab opens the checkout it started for a price again, until the checkout is paid', () => {
  const storage = createStorage()

  assert.equal(readStartedCheckout(() => storage, 'pri_monthly'), undefined)
  writeStartedCheckout(() => storage, 'pri_monthly', 'txn_01abc')
  writeStartedCheckout(() => storage, 'pri_yearly', 'txn_01def')

  assert.equal(readStartedCheckout(() => storage, 'pri_monthly'), 'txn_01abc')
  assert.equal(readStartedCheckout(() => storage, 'pri_yearly'), 'txn_01def')

  forgetStartedCheckout(() => storage, 'txn_01abc')

  assert.equal(readStartedCheckout(() => storage, 'pri_monthly'), undefined)
  assert.equal(readStartedCheckout(() => storage, 'pri_yearly'), 'txn_01def')
})

test('a closed, broken or denied storage starts a new checkout', () => {
  const fail = () => {
    throw new Error('closed')
  }
  const closed = { getItem: fail, setItem: fail }
  writeStartedCheckout(() => closed, 'pri_monthly', 'txn_01abc')
  assert.equal(readStartedCheckout(() => closed, 'pri_monthly'), undefined)

  const broken = createStorage()
  broken.setItem('numen-sync-checkouts', '{not json')
  assert.equal(readStartedCheckout(() => broken, 'pri_monthly'), undefined)

  writeStartedCheckout(fail, 'pri_monthly', 'txn_01abc')
  forgetStartedCheckout(fail, 'txn_01abc')
  assert.equal(readStartedCheckout(fail, 'pri_monthly'), undefined)
})
