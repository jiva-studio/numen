import { afterEach, describe, expect, it, vi } from 'vitest'
import { ENV_ACCOUNT_URL, ENV_ROOT_KEY, ENV_URL, getCheckoutId, isStackRequired, readStack, sendPayment } from './sync-stack.js'

const ROOT = 'e0'.repeat(32)

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('readStack', () => {
  it('reads the addresses of both servers, the root key and the optional addresses of the stand-in and the bucket', () => {
    const env = { [ENV_URL]: 'http://127.0.0.1:8787/', [ENV_ACCOUNT_URL]: 'http://127.0.0.1:8792/', [ENV_ROOT_KEY]: ROOT, NUMEN_SYNC_TEST_PAYMENT_URL: 'http://127.0.0.1:8789/' }

    expect(readStack(env)).toStrictEqual({ url: 'http://127.0.0.1:8787', accountUrl: 'http://127.0.0.1:8792', rootKey: ROOT, paymentUrl: 'http://127.0.0.1:8789', bucketUrl: undefined })
  })

  it('names no stack when an address or the root key is not set', () => {
    expect(readStack({})).toBeUndefined()
    expect(readStack({ [ENV_URL]: 'http://127.0.0.1:8787', [ENV_ACCOUNT_URL]: 'http://127.0.0.1:8792' })).toBeUndefined()
    expect(readStack({ [ENV_URL]: '', [ENV_ACCOUNT_URL]: 'http://127.0.0.1:8792', [ENV_ROOT_KEY]: ROOT })).toBeUndefined()
    expect(readStack({ [ENV_URL]: 'http://127.0.0.1:8787', [ENV_ROOT_KEY]: ROOT })).toBeUndefined()
  })

  it('refuses a root key that is not 64 hex digits', () => {
    expect(() => readStack({ [ENV_URL]: 'http://127.0.0.1:8787', [ENV_ACCOUNT_URL]: 'http://127.0.0.1:8792', [ENV_ROOT_KEY]: 'abc' })).toThrow('64 hex digits')
  })
})

describe('isStackRequired', () => {
  it('is true only when the job says 1', () => {
    expect(isStackRequired({ NUMEN_SYNC_TEST_REQUIRED: '1' })).toBe(true)
    expect(isStackRequired({ NUMEN_SYNC_TEST_REQUIRED: '0' })).toBe(false)
    expect(isStackRequired({})).toBe(false)
  })
})

describe('getCheckoutId', () => {
  it('reads the id from the address of the payment page', () => {
    expect(getCheckoutId('http://127.0.0.1:8788/pay?_ptxn=txn_12')).toBe('txn_12')
    expect(getCheckoutId('http://127.0.0.1:8788/pay?x=1&_ptxn=txn_12')).toBe('txn_12')
  })

  it('refuses an address that is no payment page', () => {
    expect(() => getCheckoutId('http://127.0.0.1:8788/')).toThrow('not the address of a payment page')
    expect(() => getCheckoutId('http://127.0.0.1:8788/pay?_ptxn=')).toThrow('not the address of a payment page')
    expect(() => getCheckoutId('http://127.0.0.1:8788/checkout?_ptxn=txn_12')).toThrow('not the address of a payment page')
  })
})

describe('sendPayment', () => {
  const stack = { url: 'http://127.0.0.1:8787', accountUrl: 'http://127.0.0.1:8792', rootKey: ROOT, paymentUrl: 'http://127.0.0.1:8789', bucketUrl: undefined }

  it('returns the subscription ID of the paid checkout', async () => {
    const post = vi.fn().mockResolvedValue(Response.json({ subscription: 'sub_42', webhook_status: 200 }))
    vi.stubGlobal('fetch', post)

    await expect(sendPayment(stack, 'chk_17')).resolves.toBe('sub_42')
    const [address, request] = post.mock.calls[0]
    expect(new URL(address).searchParams.get('checkout')).toBe('chk_17')
    expect(request).toEqual({ method: 'POST' })
  })

  it('refuses a payment response without a subscription ID', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json({ webhook_status: 200 })))

    await expect(sendPayment(stack, 'chk_17')).rejects.toThrow('the payment stand-in did not return a subscription ID')
  })
})
