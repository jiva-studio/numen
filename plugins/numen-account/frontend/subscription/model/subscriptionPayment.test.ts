import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { asValue, ReportedError, type PluginContext } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
import { createAccount } from './subscriptionAccount'
import { useSubscriptionPayment } from './subscriptionPayment'
import type { useSubscriptionSession } from './subscriptionSession'

type OpenExternal = PluginContext['identity']['openExternal']
type Session = ReturnType<typeof useSubscriptionSession>

function createDeferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

function createSession(
  readIfReachable = vi.fn<Session['actions']['readIfReachable']>(() => Promise.resolve(true)),
) {
  const account = createAccount()
  account.status.value = 'ready'
  account.phase.value = 'none'
  const session: Session = {
    account,
    server: ref(''),
    waiting: ref(false),
    isChanging: ref(false),
    problem: ref(''),
    problems: { plans: ref(''), read: ref('') },
    key: {
      typed: ref(''),
      problem: ref(''),
      isLinking: ref(false),
      link: vi.fn(() => Promise.resolve(asValue(null))),
      submit: vi.fn(() => Promise.resolve()),
    },
    actions: {
      load: vi.fn(() => Promise.resolve()),
      applyIdentity: vi.fn(() => false),
      readIfReachable,
      change: vi.fn(() => Promise.resolve()),
      manage: vi.fn(() => Promise.resolve()),
      unlink: vi.fn(() => Promise.resolve()),
      resume: vi.fn(() => Promise.resolve()),
      openPage: vi.fn(() => Promise.resolve()),
      openPlans: vi.fn(() => Promise.resolve()),
    },
  }
  return session
}

function createClient(
  createCheckout = vi.fn<SubscriptionClient['createCheckout']>(),
): SubscriptionClient {
  return {
    getSubscription: vi.fn(),
    listPlans: vi.fn(),
    changePlan: vi.fn(),
    createCheckout,
    linkSubscription: vi.fn(),
    resumeSubscription: vi.fn<SubscriptionClient['resumeSubscription']>(),
    unlinkSubscription: vi.fn(),
    createPortalSession: vi.fn(),
  }
}

function createScopedPayment(
  options: Parameters<typeof useSubscriptionPayment>[0],
  session: Session,
) {
  const scope = effectScope()
  const payment = scope.run(() => useSubscriptionPayment(options, session))
  if (payment === undefined) throw new Error('failed to create payment scope')
  return { scope, payment }
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useSubscriptionPayment', () => {
  it('reports an error thrown by polling', async () => {
    const session = createSession(vi.fn(() => Promise.reject(new ReportedError('poll failed'))))
    const client = createClient(vi.fn(() => Promise.resolve('https://pay.example/checkout')))
    const openExternal = vi.fn<OpenExternal>(() => Promise.resolve(asValue(null)))
    const { scope, payment } = createScopedPayment(
      { client, openExternal, pollEveryMs: 100, pollLimitMs: 1000 },
      session,
    )

    await payment.startPurchase('light')
    await vi.advanceTimersByTimeAsync(100)

    expect(session.problem.value).toBe('poll failed')
    scope.stop()
  })

  it('stops scheduling polls when cancelled while a poll is in flight', async () => {
    const firstPoll = createDeferred<boolean>()
    const readIfReachable = vi
      .fn<Session['actions']['readIfReachable']>()
      .mockImplementationOnce(() => firstPoll.promise)
      .mockResolvedValue(true)
    const session = createSession(readIfReachable)
    const client = createClient(vi.fn(() => Promise.resolve('https://pay.example/checkout')))
    const openExternal = vi.fn<OpenExternal>(() => Promise.resolve(asValue(null)))
    const { scope, payment } = createScopedPayment(
      { client, openExternal, pollEveryMs: 100, pollLimitMs: 1000 },
      session,
    )

    await payment.startPurchase('light')
    await vi.advanceTimersByTimeAsync(100)
    expect(readIfReachable).toHaveBeenCalledTimes(1)

    payment.cancel()
    firstPoll.resolve(true)
    await vi.advanceTimersByTimeAsync(500)

    expect(readIfReachable).toHaveBeenCalledTimes(1)
    scope.stop()
  })

  it('does not start polling when cancelled while opening the external checkout page', async () => {
    const opening = createDeferred<Awaited<ReturnType<OpenExternal>>>()
    const session = createSession()
    const client = createClient(vi.fn(() => Promise.resolve('https://pay.example/checkout')))
    const openExternal = vi.fn<OpenExternal>(() => opening.promise)
    const { scope, payment } = createScopedPayment(
      { client, openExternal, pollEveryMs: 100, pollLimitMs: 1000 },
      session,
    )

    const started = payment.startPurchase('light')
    await vi.waitFor(() => expect(openExternal).toHaveBeenCalledTimes(1))
    payment.cancel()
    opening.resolve(asValue(null))
    await started

    expect(payment.waiting.value).toBe(false)
    scope.stop()
  })

  it('ignores a superseded checkout attempt after cancel and restart, keeping the new attempt starting', async () => {
    const firstCheckout = createDeferred<string>()
    const secondCheckout = createDeferred<string>()
    const createCheckout = vi
      .fn<SubscriptionClient['createCheckout']>()
      .mockImplementationOnce(() => firstCheckout.promise)
      .mockImplementationOnce(() => secondCheckout.promise)
    const session = createSession()
    const client = createClient(createCheckout)
    const openExternal = vi.fn<OpenExternal>(() => Promise.resolve(asValue(null)))
    const { scope, payment } = createScopedPayment(
      { client, openExternal, pollEveryMs: 100, pollLimitMs: 1000 },
      session,
    )

    const first = payment.startPurchase('light')
    payment.cancel()
    const second = payment.startPurchase('plus')

    firstCheckout.resolve('https://pay.example/first')
    await first

    expect(openExternal).not.toHaveBeenCalled()
    expect(payment.starting.value).toBe(true)

    secondCheckout.resolve('https://pay.example/second')
    await second

    expect(openExternal).toHaveBeenCalledWith('https://pay.example/second')
    expect(payment.starting.value).toBe(false)
    scope.stop()
  })

  it('ignores checkout failures from a cancelled attempt', async () => {
    const checkout = createDeferred<string>()
    const session = createSession()
    const client = createClient(vi.fn(() => checkout.promise))
    const openExternal = vi.fn<OpenExternal>(() => Promise.resolve(asValue(null)))
    const { scope, payment } = createScopedPayment(
      { client, openExternal, pollEveryMs: 100, pollLimitMs: 1000 },
      session,
    )

    const started = payment.startPurchase('light')
    payment.cancel()
    checkout.reject(new Error('network error'))
    await started

    expect(session.problem.value).toBe('')
    expect(session.actions.load).not.toHaveBeenCalled()
    scope.stop()
  })
})
