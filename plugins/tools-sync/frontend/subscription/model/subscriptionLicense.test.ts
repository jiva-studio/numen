import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, effectScope, h } from 'vue'
import { mount } from '@vue/test-utils'
import { asFailure, asValue, ReportedError, type PluginContext } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
import { useSubscription } from './subscription'
import { useSubscriptionSession } from './subscriptionSession'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

type SubscriptionResponse = Awaited<ReturnType<SubscriptionClient['getSubscription']>>

const NOW = new Date('2026-11-23T12:00:00Z')

const CHECKOUT_URL = 'https://pay.example/checkout/abc'

const PORTAL_URL = 'http://127.0.0.1:8787/portal/'

const createResponse = (patch: Partial<SubscriptionResponse> = {}): SubscriptionResponse => ({
  hasIdentity: true,
  isSyncChosen: true,
  phase: 'none',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
  ...patch,
})

const GIB = 2 ** 30

const PLANS = [
  {
    id: 'basic',
    name: 'Basic',
    quotaBytes: 10 * GIB,
    priceCents: 500,
    currency: 'USD',
    period: 'month',
  },
  {
    id: 'plus',
    name: 'Plus',
    quotaBytes: 100 * GIB,
    priceCents: 1000,
    currency: 'USD',
    period: 'month',
  },
  {
    id: 'pro',
    name: 'Pro',
    quotaBytes: 250 * GIB,
    priceCents: 1500,
    currency: 'USD',
    period: 'month',
  },
] as const

const quotaOf = (plan: string): number => PLANS.find((one) => one.id === plan)?.quotaBytes ?? 0

const ACTIVE_ON_PLUS = createResponse({
  phase: 'active',
  role: 'owner',
  actions: ['changePlan', 'openBillingPortal'],
  periodEndAt: '2026-12-23T12:00:00Z',
  plan: 'plus',
  quotaBytes: 100 * GIB,
  usedBytes: 2 * GIB,
})

const createFailure = (code: string, message: string): Error =>
  Object.assign(new ReportedError(message), { code })

const createClient = (answers: readonly SubscriptionResponse[]) => {
  let read = 0
  return {
    getSubscription: vi.fn<SubscriptionClient['getSubscription']>(() => {
      const answer = answers.at(Math.min(read, answers.length - 1))
      read += 1
      return Promise.resolve(answer ?? createResponse())
    }),
    listPlans: vi.fn<SubscriptionClient['listPlans']>(() => Promise.resolve(PLANS)),
    changePlan: vi.fn<SubscriptionClient['changePlan']>((plan) =>
      Promise.resolve(createResponse({ ...ACTIVE_ON_PLUS, plan, quotaBytes: quotaOf(plan) })),
    ),
    createCheckout: vi.fn<SubscriptionClient['createCheckout']>(() =>
      Promise.resolve(CHECKOUT_URL),
    ),
    linkSubscription: vi.fn<SubscriptionClient['linkSubscription']>(() =>
      Promise.resolve({ subscription: ACTIVE_ON_PLUS }),
    ),
    resumeSubscription: vi.fn<SubscriptionClient['resumeSubscription']>(),
    unlinkSubscription: vi.fn<SubscriptionClient['unlinkSubscription']>(() =>
      Promise.resolve(createResponse()),
    ),
    createPortalSession: vi.fn<SubscriptionClient['createPortalSession']>(() =>
      Promise.resolve(PORTAL_URL),
    ),
  }
}

type OpenExternal = PluginContext['identity']['openExternal']

const createOpen = () => vi.fn<OpenExternal>(() => Promise.resolve(asValue(null)))

const NEVER_MS = 2 ** 30

const NEVER = { noIdentity: NEVER_MS, ready: NEVER_MS, unreachable: NEVER_MS }

const mountSubscription = (
  client: ReturnType<typeof createClient>,
  openExternal: ReturnType<typeof createOpen> = createOpen(),
  extra: Partial<Parameters<typeof useSubscription>[0]> = {},
) => {
  const state: { current?: ReturnType<typeof useSubscription> } = {}
  const wrapper = mount(
    defineComponent({
      setup() {
        state.current = useSubscription({
          client,
          openExternal,
          now: () => NOW,
          refreshMs: NEVER,
          ...extra,
        })
        return () => h('div')
      },
    }),
  )
  const subscription = state.current
  if (!subscription) throw new Error('the composable did not run')
  return { subscription, wrapper, openExternal }
}

describe('useSubscription license key', () => {
  it('sends the key without spaces and dashes in upper case and takes the subscription the server answers', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link(' abcde-fghij klmno-pqrst-uvwxy ')

    expect(outcome).toStrictEqual(asValue(null))
    expect(client.linkSubscription).toHaveBeenCalledExactlyOnceWith('ABCDEFGHIJKLMNOPQRSTUVWXY')
    expect(subscription.session.account.phase.value).toBe('active')
    expect(subscription.summary.planLine.value).toBe('100 GB, $10 / month, billed monthly')
  })

  it('asks the server nothing for a key with no characters', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link(' - ')

    expect(outcome).toMatchObject({ ok: false, error: { error: 'emptyKey' } })
    expect(client.linkSubscription).not.toHaveBeenCalled()
  })

  it.each([
    'noSuchKey',
    'keyUsed',
    'alreadySubscribed',
    'paymentReversed',
    'billingUnavailable',
  ] as const)('returns the refusal %s and keeps the account as it was', async (refusal) => {
    const client = createClient([createResponse()])
    client.linkSubscription.mockResolvedValue({ subscription: createResponse(), refusal })
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link('ABCDE')

    expect(outcome).toMatchObject({ ok: false, error: { error: refusal } })
    expect(subscription.session.account.phase.value).toBe('none')
  })

  it('returns the wait of too many attempts', async () => {
    const client = createClient([createResponse()])
    client.linkSubscription.mockResolvedValue({
      subscription: createResponse(),
      refusal: 'tooManyAttempts',
      retryAfterSeconds: 600,
    })
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link('ABCDE')

    expect(outcome).toStrictEqual(
      asFailure({
        error: 'tooManyAttempts',
        message:
          'The key cannot be linked now. Try again in 10 minutes. To ask us to clear the limit, write to support@numen.md with the Paddle transaction ID or the email address used at checkout.',
      }),
    )
  })

  it('names a wait of weeks in days and gives no time when the server sent none', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    const none = createResponse()
    const submit = async (retryAfterSeconds: number) => {
      client.linkSubscription.mockResolvedValueOnce({
        subscription: none,
        refusal: 'tooManyAttempts',
        retryAfterSeconds,
      })
      subscription.session.key.typed.value = 'ABCDE'
      await subscription.session.key.submit()
      return subscription.session.key.problem.value
    }

    expect(await submit(29 * 86_400 + 3600)).toContain(
      'The key cannot be linked now. Try again in 30 days. To ask us',
    )
    expect(await submit(0)).toContain('The key cannot be linked now. To ask us')
  })

  it('returns the message of a failed call', async () => {
    const client = createClient([createResponse()])
    client.linkSubscription.mockRejectedValue(
      createFailure('unavailable', 'Could not reach the sync server'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link('ABCDE')

    expect(outcome).toStrictEqual(
      asFailure({ error: 'failed', message: 'Could not reach the sync server' }),
    )
  })
})

describe('useSubscription license key text', () => {
  it('names each reason in words after the key is submitted', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    const submit = async (answer: Awaited<ReturnType<SubscriptionClient['linkSubscription']>>) => {
      client.linkSubscription.mockResolvedValueOnce(answer)
      subscription.session.key.typed.value = 'ABCDE'
      await subscription.session.key.submit()
      return subscription.session.key.problem.value
    }
    const none = createResponse()

    expect(await submit({ subscription: none, refusal: 'keyUsed' })).toBe(
      'This key is already used by another identity.',
    )
    expect(
      await submit({ subscription: none, refusal: 'tooManyAttempts', retryAfterSeconds: 600 }),
    ).toBe(
      'The key cannot be linked now. Try again in 10 minutes. To ask us to clear the limit, write to support@numen.md with the Paddle transaction ID or the email address used at checkout.',
    )
    expect(await submit({ subscription: none, refusal: 'noSuchKey' })).toContain(
      'a minute to arrive',
    )
    client.linkSubscription.mockRejectedValueOnce(createFailure('unavailable', 'down'))
    subscription.session.key.typed.value = 'ABCDE'
    await subscription.session.key.submit()
    expect(subscription.session.key.problem.value).toBe('down')
  })
})

describe('useSubscription portal', () => {
  it('opens the portal the server gives in the browser', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const { subscription, openExternal } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.manage()

    expect(openExternal).toHaveBeenCalledExactlyOnceWith(PORTAL_URL)
    expect(subscription.session.problem.value).toBe('')
  })

  it('shows the refusal of the server and opens no browser', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    client.createPortalSession.mockRejectedValue(
      createFailure('failed_precondition', 'the account has no active subscription to change'),
    )
    const { subscription, openExternal } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.manage()

    expect(openExternal).not.toHaveBeenCalled()
    expect(subscription.session.problem.value).toBe(
      'the account has no active subscription to change',
    )
  })

  it('shows why the browser did not open the portal', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const openExternal = vi.fn<OpenExternal>(() =>
      Promise.resolve(
        asFailure({ error: 'permissionDenied' as const, message: 'missing permission: link:open' }),
      ),
    )
    const { subscription } = mountSubscription(client, openExternal)
    await subscription.session.actions.load()

    await subscription.session.actions.manage()

    expect(subscription.session.problem.value).toBe('Numen Sync may not open the browser.')
  })
})

describe('useSubscription plans from the server', () => {
  it('describes the plan with the period the server lists for its id', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    client.listPlans.mockResolvedValue([
      {
        id: 'plus',
        name: 'Plus',
        quotaBytes: 100 * GIB,
        priceCents: 9600,
        currency: 'USD',
        period: 'year',
      },
    ])
    const { subscription } = mountSubscription(client)

    await subscription.session.actions.load()

    expect(subscription.summary.planLine.value).toBe('100 GB, $8 / month, billed yearly')
  })

  it('prices an offer in the currency of the plan', async () => {
    const client = createClient([createResponse()])
    client.listPlans.mockResolvedValue([
      {
        id: 'basic',
        name: 'Basic',
        quotaBytes: 10 * GIB,
        priceCents: 999,
        currency: 'EUR',
        period: 'month',
      },
    ])
    const { subscription } = mountSubscription(client)

    await subscription.session.actions.load()

    expect(subscription.offers.buyOffers.value.map((one) => one.price)).toStrictEqual(['€9.99'])
  })
})

describe('useSubscription summary', () => {
  it('has no badge and no text for an active subscription', async () => {
    const { subscription } = mountSubscription(createClient([ACTIVE_ON_PLUS]))

    await subscription.session.actions.load()

    expect(subscription.summary.view.value).toStrictEqual({
      badge: '',
      text: '',
      tone: 'positive',
    })
  })

  it('has no badge without a subscription and no plan name for a plan the client does not know', async () => {
    const none = mountSubscription(createClient([createResponse()]))
    const unknown = mountSubscription(
      createClient([createResponse({ ...ACTIVE_ON_PLUS, plan: 'gold', quotaBytes: 50 * GIB })]),
    )

    await none.subscription.session.actions.load()
    await unknown.subscription.session.actions.load()

    expect(none.subscription.summary.view.value.badge).toBe('')
    expect(unknown.subscription.summary.view.value.badge).toBe('')
  })

  it('says until when an active subscription is paid, and until when a trial runs', async () => {
    const active = mountSubscription(createClient([ACTIVE_ON_PLUS]))
    const trial = mountSubscription(
      createClient([createResponse({ ...ACTIVE_ON_PLUS, isTrial: true })]),
    )
    const none = mountSubscription(createClient([createResponse()]))

    await active.subscription.session.actions.load()
    await trial.subscription.session.actions.load()
    await none.subscription.session.actions.load()

    expect(active.subscription.summary.validity.value).toStrictEqual({
      label: 'Renews',
      date: 'December 23, 2026',
    })
    expect(trial.subscription.summary.validity.value?.label).toBe('Trial until')
    expect(none.subscription.summary.validity.value).toBeUndefined()
  })

  it('says when a canceled subscription ends, and that it renews again once resumed', async () => {
    const { subscription } = mountSubscription(
      createClient([createResponse({ ...ACTIVE_ON_PLUS, isCanceled: true }), ACTIVE_ON_PLUS]),
    )

    await subscription.session.actions.load()
    const canceled = subscription.summary.validity.value
    await subscription.session.actions.load()

    expect(canceled).toStrictEqual({
      label: 'Ends',
      date: 'December 23, 2026. Nothing more is charged.',
    })
    expect(subscription.summary.validity.value).toStrictEqual({
      label: 'Renews',
      date: 'December 23, 2026',
    })
  })

  it('gives the share of the space used, up to the whole when the space is over the quota', async () => {
    const some = mountSubscription(createClient([ACTIVE_ON_PLUS]))
    const over = mountSubscription(
      createClient([createResponse({ ...ACTIVE_ON_PLUS, usedBytes: 150 * GIB })]),
    )

    await some.subscription.session.actions.load()
    await over.subscription.session.actions.load()

    expect(some.subscription.summary.usedPercent.value).toBe(2)
    expect(over.subscription.summary.usedPercent.value).toBe(100)
  })
})

describe('useSubscriptionSession edge cases', () => {
  it('initializes server and plansProblem from defaults or settings and handles empty plans', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    client.listPlans.mockResolvedValueOnce([])
    const { subscription } = mountSubscription(client)

    expect(subscription.session.server.value).toBe('')
    expect(subscription.session.problems.plans.value).toBe('')

    await subscription.session.actions.load()
    expect(subscription.session.problems.plans.value).not.toBe('')

    const withSettings = mountSubscription(createClient([ACTIVE_ON_PLUS]), createOpen(), {
      settings: {
        get: () => 'https://sync.example' as never,
        onChange: () => ({ dispose: vi.fn() }),
      },
    })
    expect(withSettings.subscription.session.server.value).toBe('https://sync.example')
  })

  it('works without isPaused and clears problem only when recovering from unreachable', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const scope = effectScope()
    const session = scope.run(() =>
      useSubscriptionSession({
        client,
        openExternal: createOpen(),
        refreshMs: NEVER,
      }),
    )!

    await session.actions.load()
    expect(session.account.status.value).toBe('ready')

    client.createPortalSession.mockRejectedValueOnce(new ReportedError('portal down'))
    await session.actions.manage()
    expect(session.problem.value).toBe('portal down')

    await session.actions.load()
    expect(session.problem.value).toBe('portal down')

    client.getSubscription.mockRejectedValueOnce(createFailure('unavailable', 'offline'))
    await session.actions.load()
    expect(session.account.status.value).toBe('unreachable')

    await session.actions.load()
    expect(session.account.status.value).toBe('ready')
    expect(session.problem.value).toBe('')
    scope.stop()
  })

  it('loads plans only when transitioning to ready or when plans are empty', async () => {
    const client = createClient([createResponse({ hasIdentity: false })])
    const { subscription } = mountSubscription(client)

    await subscription.session.actions.load()
    expect(subscription.session.account.status.value).toBe('noIdentity')
    expect(client.listPlans).not.toHaveBeenCalled()

    client.getSubscription.mockResolvedValue(ACTIVE_ON_PLUS)
    await subscription.session.actions.load()
    expect(client.listPlans).toHaveBeenCalledTimes(1)

    await subscription.session.actions.load()
    expect(client.listPlans).toHaveBeenCalledTimes(1)

    client.getSubscription.mockRejectedValueOnce(new ReportedError('away'))
    await subscription.session.actions.load()
    await subscription.session.actions.load()
    expect(client.listPlans).toHaveBeenCalledTimes(2)
  })

  it('reports background load errors triggered by settings change', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    let onServerChange: ((address: string) => void) | undefined
    const scope = effectScope()
    const session = scope.run(() =>
      useSubscriptionSession({
        client,
        openExternal: createOpen(),
        refreshMs: NEVER,
        isPaused: () => {
          throw new ReportedError('paused failure')
        },
        settings: {
          get: () => '' as never,
          onChange: (_key, cb) => {
            onServerChange = cb as (address: string) => void
            return { dispose: vi.fn() }
          },
        },
      }),
    )!

    onServerChange?.('https://new.example')
    await Promise.resolve()
    await Promise.resolve()
    expect(session.problem.value).toBe('paused failure')
    scope.stop()
  })

  it('cancels prior refresh timers, skips tick while waiting, uses noIdentity interval, and stops on dispose', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const disposeSettings = vi.fn()
    const { subscription, wrapper } = mountSubscription(client, createOpen(), {
      refreshMs: { noIdentity: 200, ready: 1000, unreachable: 5000 },
      settings: {
        get: () => '' as never,
        onChange: () => ({ dispose: disposeSettings }),
      },
    })

    await subscription.session.actions.load()
    await subscription.session.actions.load()
    client.getSubscription.mockClear()

    await vi.advanceTimersByTimeAsync(1000)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)

    subscription.session.waiting.value = true
    client.getSubscription.mockClear()
    await vi.advanceTimersByTimeAsync(1000)
    expect(client.getSubscription).not.toHaveBeenCalled()

    subscription.session.waiting.value = false
    client.getSubscription.mockResolvedValue(createResponse({ hasIdentity: false }))
    await subscription.session.actions.load()
    client.getSubscription.mockClear()
    await vi.advanceTimersByTimeAsync(200)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)

    wrapper.unmount()
    expect(disposeSettings).toHaveBeenCalledTimes(1)
    client.getSubscription.mockClear()
    await vi.advanceTimersByTimeAsync(10_000)
    expect(client.getSubscription).not.toHaveBeenCalled()
  })

  it('does not schedule a refresh if disposed while load is in flight', async () => {
    let finish!: (res: SubscriptionResponse) => void
    const client = createClient([ACTIVE_ON_PLUS])
    client.getSubscription.mockImplementationOnce(
      () => new Promise((resolve) => (finish = resolve)),
    )
    const { subscription, wrapper } = mountSubscription(client, createOpen(), {
      refreshMs: { noIdentity: 200, ready: 500, unreachable: 5000 },
    })

    const loading = subscription.session.actions.load()
    wrapper.unmount()
    finish(ACTIVE_ON_PLUS)
    await loading

    client.getSubscription.mockClear()
    await vi.advanceTimersByTimeAsync(5000)
    expect(client.getSubscription).not.toHaveBeenCalled()
  })

  it('returns reachability from readIfReachable and handles change error codes and clearing', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const { subscription } = mountSubscription(client)

    expect(await subscription.session.actions.readIfReachable()).toBe(true)

    client.getSubscription.mockRejectedValueOnce(new ReportedError('offline'))
    expect(await subscription.session.actions.readIfReachable()).toBe(false)

    client.getSubscription.mockClear()
    client.changePlan.mockRejectedValueOnce(createFailure('internal', 'server error'))
    await subscription.session.actions.change('pro')
    expect(subscription.session.problem.value).toBe('server error')
    expect(client.getSubscription).not.toHaveBeenCalled()

    await subscription.session.actions.change('pro')
    expect(subscription.session.problem.value).toBe('')
  })
})
