import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, effectScope, h } from 'vue'
import { mount } from '@vue/test-utils'
import { asFailure, asValue, ReportedError, type PluginContext } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
import { useSubscription } from './subscription'
import { useSubscriptionSession } from './subscriptionSession'

type SubscriptionResponse = Awaited<ReturnType<SubscriptionClient['getSubscription']>>

const NOW = new Date('2026-11-23T12:00:00Z')
const CHECKOUT_URL = 'https://pay.example/checkout/abc'
const PORTAL_URL = 'http://127.0.0.1:8787/portal/'
const NOT_SEEN = 'The payment is not seen yet. Open this page again after you pay.'

const createResponse = (patch: Partial<SubscriptionResponse> = {}): SubscriptionResponse => ({
  hasIdentity: true,
  phase: 'none',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
  ...patch,
})

const ACTIVE = createResponse({
  phase: 'active',
  role: 'owner',
  actions: ['changePlan', 'openBillingPortal'],
  periodEndAt: '2026-12-23T12:00:00Z',
  writesEndAt: '2026-12-30T12:00:00Z',
  deleteAt: '2027-02-28T12:00:00Z',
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

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useSubscription on load', () => {
  it('is loading until the server answers', async () => {
    const { subscription } = mountSubscription(createClient([createResponse()]))

    expect(subscription.session.account.status.value).toBe('loading')
    await subscription.session.actions.load()
  })

  it('is ready with the phase none and offers to buy for an identity without a subscription', async () => {
    const { subscription } = mountSubscription(createClient([createResponse()]))

    await subscription.session.actions.load()

    expect(subscription.session.account.status.value).toBe('ready')
    expect(subscription.session.account.phase.value).toBe('none')
    expect(subscription.offers.canBuy.value).toBe(true)
  })

  it('is ready with the phase active and does not offer to buy', async () => {
    const { subscription } = mountSubscription(createClient([ACTIVE]))

    await subscription.session.actions.load()

    expect(subscription.session.account.phase.value).toBe('active')
    expect(subscription.offers.canBuy.value).toBe(false)
  })

  it('offers to buy in each phase that is not active', async () => {
    for (const phase of ['none', 'grace', 'readOnly', 'deleted'] as const) {
      const { subscription } = mountSubscription(createClient([createResponse({ phase })]))

      await subscription.session.actions.load()

      expect(subscription.offers.canBuy.value, phase).toBe(true)
    }
  })

  it('is noIdentity and offers nothing when the device has no identity', async () => {
    const { subscription } = mountSubscription(
      createClient([createResponse({ hasIdentity: false, phase: '' })]),
    )

    await subscription.session.actions.load()

    expect(subscription.session.account.status.value).toBe('noIdentity')
    expect(subscription.offers.canBuy.value).toBe(false)
  })

  it('is unreachable and offers nothing when the server does not answer', async () => {
    const client = createClient([createResponse()])
    client.getSubscription.mockRejectedValue(
      createFailure('unavailable', 'Could not reach the sync server'),
    )
    const { subscription } = mountSubscription(client)

    await subscription.session.actions.load()

    expect(subscription.session.account.status.value).toBe('unreachable')
    expect(subscription.offers.canBuy.value).toBe(false)
  })
})

describe('useSubscription following the account and the server', () => {
  const NO_IDENTITY = createResponse({ hasIdentity: false, phase: '' })
  const unreachable = () => createFailure('unavailable', 'Could not reach the sync server')

  it('shows the plans by itself when the identity appears after the card is open', async () => {
    const client = createClient([NO_IDENTITY, NO_IDENTITY, createResponse()])
    const { subscription } = mountSubscription(client, createOpen(), {
      refreshMs: { ...NEVER, noIdentity: 3000 },
    })
    await subscription.session.actions.load()
    expect(subscription.session.account.status.value).toBe('noIdentity')

    await vi.advanceTimersByTimeAsync(6000)

    expect(subscription.session.account.status.value).toBe('ready')
    expect(subscription.offers.buyOffers.value.map((one) => one.id)).toStrictEqual([
      'basic',
      'plus',
      'pro',
    ])
  })

  it('shows no identity by itself when the identity is removed', async () => {
    const client = createClient([createResponse(), NO_IDENTITY])
    const { subscription } = mountSubscription(client, createOpen(), {
      refreshMs: { ...NEVER, ready: 10_000 },
    })
    await subscription.session.actions.load()

    await vi.advanceTimersByTimeAsync(10_000)

    expect(subscription.session.account.status.value).toBe('noIdentity')
    expect(subscription.offers.buyOffers.value).toStrictEqual([])
  })

  it('tries the unreachable server again every 30 seconds and recovers when it answers', async () => {
    const client = createClient([createResponse()])
    client.getSubscription
      .mockRejectedValueOnce(unreachable())
      .mockRejectedValueOnce(unreachable())
      .mockResolvedValue(createResponse())
    const { subscription } = mountSubscription(client, createOpen(), {
      refreshMs: { ...NEVER, unreachable: 30_000 },
    })
    await subscription.session.actions.load()
    expect(subscription.session.account.status.value).toBe('unreachable')

    await vi.advanceTimersByTimeAsync(29_999)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(subscription.session.account.status.value).toBe('unreachable')
    await vi.advanceTimersByTimeAsync(30_000)

    expect(subscription.session.account.status.value).toBe('ready')
    expect(subscription.offers.buyOffers.value).toHaveLength(3)
  })

  it('says the server is not available and follows the setting', async () => {
    const client = createClient([createResponse()])
    client.getSubscription.mockRejectedValue(unreachable())
    let notify: (value: string) => void = () => undefined
    const settings = {
      get: <T>() => 'https://sync.numen.md' as T,
      onChange: <T>(_key: string, handler: (value: T) => void) => {
        notify = handler as (value: string) => void
        return { dispose: () => undefined }
      },
    }
    const { subscription } = mountSubscription(client, createOpen(), { settings })
    await subscription.session.actions.load()
    expect(subscription.summary.view.value.text).toBe('The sync server is not available.')

    notify('http://127.0.0.1:8787')
    await vi.advanceTimersByTimeAsync(0)

    expect(subscription.session.server.value).toBe('http://127.0.0.1:8787')
    expect(subscription.summary.view.value.text).toBe('The sync server is not available.')
  })

  it('loads the charge timing for the next change from the new plan catalog', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    client.listPlans.mockResolvedValueOnce(PLANS.map((plan) => ({ ...plan, isChargedNow: false })))
    await subscription.session.actions.change('pro')
    expect(subscription.session.account.plan.value).toBe('pro')
    expect(subscription.offers.changeOffers.value.map((plan) => plan.isChargedNow)).toStrictEqual([
      false,
      false,
      false,
    ])
  })

  it('loads the new catalog after unlink and ignores prices from a pending member catalog', async () => {
    const member = createResponse({ ...ACTIVE, role: 'member', actions: ['unlink'] })
    const client = createClient([member])
    const { subscription } = mountSubscription(client)
    let finishCatalog!: (plans: readonly (typeof PLANS)[number][]) => void
    client.listPlans.mockReturnValueOnce(
      new Promise((resolve) => {
        finishCatalog = resolve
      }),
    )
    const loading = subscription.session.actions.load()
    await vi.advanceTimersByTimeAsync(0)
    expect(client.listPlans).toHaveBeenCalledOnce()

    const plansAfterUnlink = PLANS.map((plan) => ({ ...plan, isChargedNow: false }))
    client.listPlans.mockResolvedValueOnce(plansAfterUnlink)
    await subscription.session.actions.unlink()
    expect(subscription.session.account.plans.value).toStrictEqual(plansAfterUnlink)

    finishCatalog(PLANS)
    await loading
    expect(subscription.session.account.plans.value).toStrictEqual(plansAfterUnlink)
  })

  it('keeps the recovered subscription when a refresh started before a lost unlink response', async () => {
    const member = createResponse({ ...ACTIVE, role: 'member', actions: ['unlink'] })
    const client = createClient([member])
    const { subscription } = mountSubscription(client)
    const { actions, account } = subscription.session
    await actions.load()
    let finishRead!: (state: SubscriptionResponse) => void
    client.getSubscription.mockReturnValueOnce(
      new Promise((resolve) => {
        finishRead = resolve
      }),
    )
    const earlier = actions.readIfReachable()
    client.unlinkSubscription.mockRejectedValueOnce(unreachable())
    client.getSubscription.mockResolvedValueOnce(createResponse())
    await actions.unlink()
    finishRead(member)
    await earlier
    expect(account.phase.value).toBe('none')
    expect(subscription.offers.actions.canUnlink.value).toBe(false)
  })

  it('keeps the new server clear of an unlink error during recovery', async () => {
    const member = createResponse({ ...ACTIVE, role: 'member', actions: ['unlink'] })
    const client = createClient([member])
    let notify!: (address: string) => void
    const { subscription } = mountSubscription(client, createOpen(), {
      settings: {
        get: () => '' as never,
        onChange: (_key, handler) => {
          notify = handler as (address: string) => void
          return { dispose: vi.fn() }
        },
      },
    })
    const { actions, problem, account } = subscription.session
    await actions.load()
    let finishRecovery!: (state: SubscriptionResponse) => void
    client.unlinkSubscription.mockRejectedValueOnce(unreachable())
    client.getSubscription.mockReturnValueOnce(
      new Promise((resolve) => {
        finishRecovery = resolve
      }),
    )
    const pending = actions.unlink()
    await Promise.resolve()
    client.getSubscription.mockResolvedValueOnce(ACTIVE_ON_PLUS)
    notify('https://other.example')
    await vi.advanceTimersByTimeAsync(0)
    finishRecovery(member)
    await pending
    expect(account.billing.value.role).toBe('owner')
    expect(problem.value).toBe('')
  })

  it('reads again at once when the server setting changes', async () => {
    const client = createClient([createResponse()])
    client.getSubscription.mockRejectedValueOnce(unreachable())
    let notify: (value: string) => void = () => undefined
    const settings = {
      get: <T>() => 'https://sync.numen.md' as T,
      onChange: <T>(_key: string, handler: (value: T) => void) => {
        notify = handler as (value: string) => void
        return { dispose: () => undefined }
      },
    }
    const { subscription } = mountSubscription(client, createOpen(), { settings })
    await subscription.session.actions.load()

    notify('http://127.0.0.1:8787')
    await vi.advanceTimersByTimeAsync(0)

    expect(subscription.session.account.status.value).toBe('ready')
  })
})

describe('useSubscription startPurchase', () => {
  it('opens the payment page in the system browser and waits for the payment', async () => {
    const { subscription, openExternal } = mountSubscription(createClient([createResponse()]))
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('plus')

    expect(openExternal).toHaveBeenCalledExactlyOnceWith(CHECKOUT_URL)
    expect(subscription.payment.waiting.value).toBe(true)
  })

  it('asks the server again every 3 seconds and ends when the phase is active', async () => {
    const client = createClient([createResponse(), createResponse(), createResponse(), ACTIVE])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')
    expect(client.getSubscription).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(2999)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(client.getSubscription).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(6000)

    expect(subscription.session.account.phase.value).toBe('active')
    expect(subscription.payment.waiting.value).toBe(false)
    const reads = client.getSubscription.mock.calls.length
    await vi.advanceTimersByTimeAsync(30_000)
    expect(client.getSubscription).toHaveBeenCalledTimes(reads)
  })

  it('gives up after 10 minutes and says the payment is not seen yet', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')

    await vi.advanceTimersByTimeAsync(600_000)

    expect(subscription.payment.waiting.value).toBe(false)
    expect(subscription.session.problem.value).toBe(NOT_SEEN)
    const reads = client.getSubscription.mock.calls.length
    await vi.advanceTimersByTimeAsync(30_000)
    expect(client.getSubscription).toHaveBeenCalledTimes(reads)
  })

  it('asks the server no more once the person stops waiting', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')

    subscription.payment.cancel()
    await vi.advanceTimersByTimeAsync(600_000)

    expect(subscription.payment.waiting.value).toBe(false)
    expect(subscription.session.problem.value).toBe('')
    expect(client.getSubscription).toHaveBeenCalledTimes(1)
  })

  it('opens no payment page when the person stops waiting before it is ready', async () => {
    const client = createClient([createResponse()])
    let openCheckout: (url: string) => void = () => undefined
    client.createCheckout.mockReturnValue(
      new Promise<string>((resolve) => {
        openCheckout = resolve
      }),
    )
    const { subscription, openExternal } = mountSubscription(client)
    await subscription.session.actions.load()

    const bought = subscription.payment.startPurchase('plus')
    subscription.payment.cancel()
    openCheckout(CHECKOUT_URL)
    await bought

    expect(openExternal).not.toHaveBeenCalled()
    expect(subscription.payment.starting.value).toBe(false)
    expect(subscription.payment.waiting.value).toBe(false)
  })

  it('is still waiting just before the 10 minutes end', async () => {
    const { subscription } = mountSubscription(createClient([createResponse()]))
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')

    await vi.advanceTimersByTimeAsync(599_000)

    expect(subscription.payment.waiting.value).toBe(true)
    expect(subscription.session.problem.value).toBe('')
  })

  it('stops asking the server when the view is removed', async () => {
    const client = createClient([createResponse()])
    const { subscription, wrapper } = mountSubscription(client)
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')
    await vi.advanceTimersByTimeAsync(3000)
    const reads = client.getSubscription.mock.calls.length

    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(60_000)

    expect(client.getSubscription).toHaveBeenCalledTimes(reads)
  })

  it('shows the problem and asks no more when the browser cannot open the page', async () => {
    const client = createClient([createResponse()])
    const openExternal = vi.fn<OpenExternal>(() =>
      Promise.resolve(asFailure({ error: 'notWebAddress' as const, message: 'not a web address' })),
    )
    const { subscription } = mountSubscription(client, openExternal)
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('plus')
    await vi.advanceTimersByTimeAsync(30_000)

    expect(subscription.session.problem.value).toBe(
      'The page has an address the browser cannot open.',
    )
    expect(subscription.payment.waiting.value).toBe(false)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)
  })

  it('shows the problem and opens nothing when the server refuses the payment page', async () => {
    const client = createClient([createResponse()])
    client.createCheckout.mockRejectedValue(
      createFailure('failed_precondition', 'the sync server does not sell subscriptions'),
    )
    const { subscription, openExternal } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('plus')

    expect(subscription.session.problem.value).toContain(
      'the sync server does not sell subscriptions',
    )
    expect(openExternal).not.toHaveBeenCalled()
  })

  it('reads the subscription again and opens nothing when the server says it is active already', async () => {
    const client = createClient([createResponse(), ACTIVE])
    client.createCheckout.mockRejectedValue(
      createFailure('already_exists', 'the account has an active subscription'),
    )
    const { subscription, openExternal } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('plus')

    expect(subscription.session.account.phase.value).toBe('active')
    expect(subscription.offers.canBuy.value).toBe(false)
    expect(openExternal).not.toHaveBeenCalled()
  })
})

describe('useSubscription plans', () => {
  it('offers to buy every plan with its size and price when the account has no subscription', async () => {
    const { subscription } = mountSubscription(createClient([createResponse()]))

    await subscription.session.actions.load()

    expect(subscription.offers.buyOffers.value).toStrictEqual([
      { id: 'basic', period: 'month', size: '10 GB', price: '$5', periodPrice: '$5' },
      { id: 'plus', period: 'month', size: '100 GB', price: '$10', periodPrice: '$10' },
      { id: 'pro', period: 'month', size: '250 GB', price: '$15', periodPrice: '$15' },
    ])
    expect(subscription.offers.changeOffers.value).toStrictEqual([])
  })

  it('offers to buy every plan in each phase that is not active', async () => {
    for (const phase of ['grace', 'readOnly', 'deleted'] as const) {
      const { subscription } = mountSubscription(
        createClient([createResponse({ phase, plan: 'plus', quotaBytes: 100 * GIB })]),
      )

      await subscription.session.actions.load()

      expect(
        subscription.offers.buyOffers.value.map((one) => one.id),
        phase,
      ).toStrictEqual(['basic', 'plus', 'pro'])
      expect(subscription.offers.changeOffers.value, phase).toStrictEqual([])
    }
  })

  it('lists every plan to change to with the current one and offers to buy none while the subscription is active', async () => {
    const { subscription } = mountSubscription(createClient([ACTIVE_ON_PLUS]))

    await subscription.session.actions.load()

    expect(subscription.offers.buyOffers.value).toStrictEqual([])
    expect(subscription.offers.changeOffers.value).toStrictEqual([
      { id: 'basic', period: 'month', size: '10 GB', price: '$5', periodPrice: '$5' },
      { id: 'plus', period: 'month', size: '100 GB', price: '$10', periodPrice: '$10' },
      { id: 'pro', period: 'month', size: '250 GB', price: '$15', periodPrice: '$15' },
    ])
    expect(subscription.offers.currentOffer.value).toStrictEqual({
      id: 'plus',
      period: 'month',
      size: '100 GB',
      price: '$10',
      periodPrice: '$10',
    })
  })

  it('knows no current plan when the account has a plan the client does not know', async () => {
    const unknown = createResponse({ ...ACTIVE_ON_PLUS, plan: 'gold', quotaBytes: 50 * GIB })
    const { subscription } = mountSubscription(createClient([unknown]))

    await subscription.session.actions.load()

    expect(subscription.offers.changeOffers.value.map((one) => one.id)).toStrictEqual([
      'basic',
      'plus',
      'pro',
    ])
    expect(subscription.offers.currentOffer.value).toBeUndefined()
  })

  it('offers nothing when the device has no identity', async () => {
    const { subscription } = mountSubscription(
      createClient([createResponse({ hasIdentity: false, phase: '' })]),
    )

    await subscription.session.actions.load()

    expect(subscription.offers.buyOffers.value).toStrictEqual([])
    expect(subscription.offers.changeOffers.value).toStrictEqual([])
  })

  it('describes the plan with its size, price and billing after the subscription ended', async () => {
    const ended = createResponse({ phase: 'readOnly', plan: 'plus', quotaBytes: 100 * GIB })
    const { subscription } = mountSubscription(createClient([ended]))

    await subscription.session.actions.load()

    expect(subscription.summary.planLine.value).toBe('100 GB, $10 / month, billed monthly')
  })

  it('names only the size of a plan the client does not know', async () => {
    const unknown = createResponse({ ...ACTIVE_ON_PLUS, plan: 'gold', quotaBytes: 50 * GIB })
    const { subscription } = mountSubscription(createClient([unknown]))

    await subscription.session.actions.load()

    expect(subscription.summary.planLine.value).toBe('50 GB')
  })

  it('has no plan line without a subscription', async () => {
    const { subscription } = mountSubscription(createClient([createResponse()]))

    await subscription.session.actions.load()

    expect(subscription.summary.planLine.value).toBe('')
    expect(subscription.summary.usage.value).toBe('')
  })

  it('shows the space used against the plan while the subscription is active', async () => {
    const { subscription } = mountSubscription(createClient([ACTIVE_ON_PLUS]))

    await subscription.session.actions.load()

    expect(subscription.summary.usage.value).toBe('2 GB of 100 GB')
    expect(subscription.summary.isFull.value).toBe(false)
  })

  it('shows the used space above the plan and says the cloud is full', async () => {
    const over = createResponse({
      ...ACTIVE_ON_PLUS,
      plan: 'basic',
      quotaBytes: 10 * GIB,
      usedBytes: 20 * GIB,
    })
    const { subscription } = mountSubscription(createClient([over]))

    await subscription.session.actions.load()

    expect(subscription.summary.usage.value).toBe('20 GB of 10 GB')
    expect(subscription.summary.isFull.value).toBe(true)
  })

  it('says the cloud is full when the used space equals the plan', async () => {
    const full = createResponse({
      ...ACTIVE_ON_PLUS,
      plan: 'basic',
      quotaBytes: 10 * GIB,
      usedBytes: 10 * GIB,
    })
    const { subscription } = mountSubscription(createClient([full]))

    await subscription.session.actions.load()

    expect(subscription.summary.isFull.value).toBe(true)
  })

  it('has no offers when the server cannot list the plans, and shows the problem', async () => {
    const client = createClient([createResponse()])
    client.listPlans.mockRejectedValue(
      createFailure('failed_precondition', 'the sync server does not sell subscriptions'),
    )
    const { subscription } = mountSubscription(client)

    await subscription.session.actions.load()

    expect(subscription.offers.buyOffers.value).toStrictEqual([])
    expect(subscription.session.plansProblem.value).toBe(
      'The plans could not be loaded: the sync server does not sell subscriptions',
    )
  })

  it('lists the plans and drops the problem when the next read of the plans works', async () => {
    const client = createClient([createResponse(), createResponse()])
    client.listPlans.mockRejectedValueOnce(createFailure('unavailable', 'no answer'))
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.load()

    expect(subscription.offers.buyOffers.value).not.toStrictEqual([])
    expect(subscription.session.plansProblem.value).toBe('')
  })
})

describe('useSubscription purchase of a plan', () => {
  it('asks the payment page of the plan the person chose', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('pro')

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('pro')
  })

  it('is starting until the payment page opens and asks one payment page for two clicks', async () => {
    const client = createClient([createResponse()])
    let openCheckout: (url: string) => void = () => undefined
    client.createCheckout.mockReturnValue(
      new Promise<string>((resolve) => {
        openCheckout = resolve
      }),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const first = subscription.payment.startPurchase('pro')
    expect(subscription.payment.starting.value).toBe(true)
    await subscription.payment.startPurchase('plus')
    openCheckout(CHECKOUT_URL)
    await first

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('pro')
    expect(subscription.payment.starting.value).toBe(false)
    expect(subscription.payment.waiting.value).toBe(true)
  })
})

describe('useSubscription change of the plan', () => {
  it('asks the server to change the plan and shows the new plan at once', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const { subscription, openExternal } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('pro')

    expect(client.changePlan).toHaveBeenCalledExactlyOnceWith('pro')
    expect(subscription.summary.planLine.value).toBe('250 GB, $15 / month, billed monthly')
    expect(subscription.offers.currentOffer.value?.id).toBe('pro')
    expect(openExternal).not.toHaveBeenCalled()
    expect(subscription.payment.waiting.value).toBe(false)
  })

  it('shows the problem and keeps the plan when the server refuses the change', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    client.changePlan.mockRejectedValue(
      createFailure('unavailable', 'Could not reach the sync server'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('pro')

    expect(subscription.session.problem.value).toContain('Could not reach the sync server')
    expect(subscription.summary.planLine.value).toBe('100 GB, $10 / month, billed monthly')
  })

  it('shows the refusal and reads the subscription again when the server says the plan is the plan of the identity', async () => {
    const client = createClient([
      ACTIVE_ON_PLUS,
      createResponse({ ...ACTIVE_ON_PLUS, plan: 'pro', quotaBytes: 250 * GIB }),
    ])
    client.changePlan.mockRejectedValue(
      createFailure('already_exists', 'the account has this plan already'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('pro')

    expect(subscription.summary.planLine.value).toBe('250 GB, $15 / month, billed monthly')
    expect(subscription.session.problem.value).toBe('the account has this plan already')
  })

  it('shows the refusal and reads the subscription again when the server says there is no active subscription', async () => {
    const client = createClient([
      ACTIVE_ON_PLUS,
      createResponse({ phase: 'grace', plan: 'plus', quotaBytes: 100 * GIB }),
    ])
    client.changePlan.mockRejectedValue(
      createFailure('failed_precondition', 'the account has no active subscription to change'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('pro')

    expect(subscription.session.account.phase.value).toBe('grace')
    expect(subscription.offers.changeOffers.value).toStrictEqual([])
    expect(subscription.session.problem.value).toBe(
      'the account has no active subscription to change',
    )
  })

  it('shows the refusal and keeps the plan when the server sells no subscriptions', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    client.changePlan.mockRejectedValue(
      createFailure('failed_precondition', 'the sync server does not sell subscriptions'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('pro')

    expect(subscription.session.problem.value).toBe('the sync server does not sell subscriptions')
    expect(subscription.summary.planLine.value).toBe('100 GB, $10 / month, billed monthly')
  })
})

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
          'The key cannot be linked now. Try again in 10 minutes. To ask us to clear the limit, write to support@jiva.studio with the Creem order number or the email address used at checkout.',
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
      'The key cannot be linked now. Try again in 10 minutes. To ask us to clear the limit, write to support@jiva.studio with the Creem order number or the email address used at checkout.',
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
    expect(subscription.session.plansProblem.value).toBe('')

    await subscription.session.actions.load()
    expect(subscription.session.plansProblem.value).not.toBe('')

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

    client.getSubscription.mockRejectedValueOnce(new ReportedError('offline'))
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
