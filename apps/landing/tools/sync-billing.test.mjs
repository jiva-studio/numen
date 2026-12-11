/**
 * How the Numen Sync page starts a checkout and recovers a key at a sync server, a local stand-in that answers as the
 * real one does, and which Paddle prices the build takes.
 */
import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import test from 'node:test'
import {
  getCheckoutErrorText,
  getRecoverErrorText,
  getSuccessUrl,
  recoverKey,
  startCheckout,
} from '../src/scripts/sync-billing.ts'
import { checkClientToken, getPlanPrices } from '../src/components/page/sync-prices.ts'

const PRICE_100_GB_MONTHLY = 'pri_01m9jscyfq67wjz8s1h2hqgsfy'

/** Starts a server that answers each path with the status, body and headers given, and keeps the requests it read. */
async function startServer(answers) {
  const requests = []
  const server = createServer((request, response) => {
    let body = ''
    request.on('data', (chunk) => (body += chunk))
    request.on('end', () => {
      requests.push({
        method: request.method,
        path: request.url,
        type: request.headers['content-type'],
        body,
      })
      const answer = answers[request.url] ?? { status: 404, body: '' }
      response.writeHead(answer.status, { 'Content-Type': 'application/json', ...answer.headers })
      response.end(typeof answer.body === 'string' ? answer.body : JSON.stringify(answer.body))
    })
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()
  return {
    url: `http://127.0.0.1:${port}`,
    requests,
    close: () => new Promise((resolve) => server.close(resolve)),
  }
}

test('a checkout posts the price id and returns the transaction id', async (t) => {
  const server = await startServer({
    '/billing/checkout': { status: 200, body: { transaction_id: 'txn_01abc' } },
  })
  t.after(server.close)

  const result = await startCheckout(server.url, PRICE_100_GB_MONTHLY)

  assert.deepEqual(result, { ok: true, value: 'txn_01abc' })
  assert.deepEqual(server.requests, [
    {
      method: 'POST',
      path: '/billing/checkout',
      type: 'application/json',
      body: JSON.stringify({ price_id: PRICE_100_GB_MONTHLY }),
    },
  ])
})

test('a refused checkout names the refusal and the wait the server asks for', async (t) => {
  const server = await startServer({
    '/billing/checkout': {
      status: 429,
      body: { error: 'rate_limited' },
      headers: { 'Retry-After': '600' },
    },
  })
  t.after(server.close)

  const result = await startCheckout(server.url, PRICE_100_GB_MONTHLY)

  assert.deepEqual(result, { ok: false, error: 'rate_limited', retryAfterSeconds: 600 })
  assert.equal(
    getCheckoutErrorText(result),
    'Too many checkouts were started from your network. Try again in 10 minutes.',
  )
})

test('each checkout refusal has its own text', () => {
  assert.equal(
    getCheckoutErrorText({ error: 'unknown_price' }),
    'This plan cannot be bought at the moment. Reload the page and try again.',
  )
  assert.equal(
    getCheckoutErrorText({ error: 'unavailable' }),
    'The payment service did not answer. Try again in a few minutes.',
  )
  assert.equal(
    getCheckoutErrorText({ error: 'rate_limited' }),
    'Too many checkouts were started from your network. Try again later.',
  )
  assert.equal(
    getCheckoutErrorText({ error: 'origin' }),
    'The checkout could not be started. Try again later or write to support.',
  )
})

test('an answer that is not the contract is unexpected, and an unreachable server is a network failure', async (t) => {
  const server = await startServer({
    '/billing/checkout': { status: 200, body: { transaction: 'txn_01abc' } },
    '/billing/key/recover': { status: 502, body: '<html>Bad gateway</html>' },
  })
  t.after(server.close)

  assert.deepEqual(await startCheckout(server.url, PRICE_100_GB_MONTHLY), {
    ok: false,
    error: 'unexpected',
  })
  assert.deepEqual(await recoverKey(server.url, 'txn_01abc'), { ok: false, error: 'unexpected' })

  await server.close()
  const unreachable = await startCheckout(server.url, PRICE_100_GB_MONTHLY)
  assert.deepEqual(unreachable, { ok: false, error: 'network' })
  assert.equal(
    getCheckoutErrorText(unreachable),
    'The Numen Sync server could not be reached. Check your connection and try again.',
  )
})

test('a key recovery posts the transaction id and returns the new key', async (t) => {
  const server = await startServer({
    '/billing/key/recover': { status: 200, body: { license_key: 'AAAAA-BBBBB-CCCCC-DDDDD-EEEEE' } },
  })
  t.after(server.close)

  const result = await recoverKey(server.url, 'txn_01abc')

  assert.deepEqual(result, { ok: true, value: 'AAAAA-BBBBB-CCCCC-DDDDD-EEEEE' })
  assert.equal(server.requests[0].path, '/billing/key/recover')
  assert.equal(server.requests[0].body, JSON.stringify({ transaction_id: 'txn_01abc' }))
})

test('a linked subscription and an unknown transaction get no key and say why', async (t) => {
  const server = await startServer({
    '/billing/key/recover': { status: 409, body: { error: 'already_linked' } },
  })
  t.after(server.close)

  const linked = await recoverKey(server.url, 'txn_01abc')

  assert.deepEqual(linked, { ok: false, error: 'already_linked' })
  assert.match(
    getRecoverErrorText(linked),
    /^This subscription is already linked to a Numen Identity, so you do not need a key\./,
  )
  assert.match(
    getRecoverErrorText({ error: 'not_found' }),
    /^No website purchase with this transaction ID can get a new key\./,
  )
})

test('the checkout returns to the page of the sync server that shows the key of the transaction', () => {
  assert.equal(
    getSuccessUrl('https://sync.numen.md', 'txn_01abc'),
    'https://sync.numen.md/billing/done?transaction_id=txn_01abc',
  )
})

test('the sandbox sells every plan monthly and yearly, and a production build without live price ids fails', () => {
  assert.deepEqual(getPlanPrices('sandbox', 'gb100'), {
    monthly: PRICE_100_GB_MONTHLY,
    yearly: 'pri_01m9jscymhtxwa430ct4bgzsbc',
  })
  assert.throws(
    () => getPlanPrices('production', 'gb10'),
    /production environment has no price ids for the plan gb10/,
  )
})

test('a client token of the other Paddle environment fails the build', () => {
  assert.doesNotThrow(() => checkClientToken('sandbox', 'test_0123456789abcdef'))
  assert.throws(
    () => checkClientToken('production', 'test_0123456789abcdef'),
    /not a client token of the Paddle production environment/,
  )
  assert.throws(
    () => checkClientToken('sandbox', 'live_0123456789abcdef'),
    /not a client token of the Paddle sandbox environment/,
  )
})
