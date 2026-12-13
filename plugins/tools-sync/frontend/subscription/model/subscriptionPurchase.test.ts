import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, shallowRef } from 'vue'
import { mount } from '@vue/test-utils'
import { asFailure, asValue, ReportedError, type PluginContext } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
import type { StatusChange } from '../../vaults/api/vaults'
import { useSubscription } from './subscription'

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

const NOT_SEEN = 'The payment is not seen yet. Open this page again after you pay.'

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

describe('useSubscription startPurchase', () => {
  it('opens the payment page in the system browser and waits for the payment', async () => {
    const { subscription, openExternal } = mountSubscription(createClient([createResponse()]))
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('plus')

    expect(openExternal).toHaveBeenCalledExactlyOnceWith(CHECKOUT_URL)
    expect(subscription.payment.waiting.value).toBe(true)
  })

  it('asks the server every 3 seconds and ends when the phase is active', async () => {
    const client = createClient([createResponse(), createResponse(), createResponse(), ACTIVE])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')
    expect(client.getSubscription).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(2999)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(client.getSubscription).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(3000)
    expect(client.getSubscription).toHaveBeenCalledTimes(3)
    await vi.advanceTimersByTimeAsync(3000)

    expect(client.getSubscription).toHaveBeenCalledTimes(4)
    expect(subscription.session.account.phase.value).toBe('active')
    expect(subscription.payment.waiting.value).toBe(false)
    await vi.advanceTimersByTimeAsync(30_000)
    expect(client.getSubscription).toHaveBeenCalledTimes(4)
  })

  it('keeps waiting while the subscription is still canceled and ends when the new one renews', async () => {
    const canceled = createResponse({ ...ACTIVE_ON_PLUS, isCanceled: true })
    const client = createClient([canceled, canceled, ACTIVE_ON_PLUS])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')

    await vi.advanceTimersByTimeAsync(3000)
    expect(subscription.payment.waiting.value).toBe(true)
    await vi.advanceTimersByTimeAsync(3000)

    expect(client.getSubscription).toHaveBeenCalledTimes(3)
    expect(subscription.payment.waiting.value).toBe(false)
    expect(subscription.session.account.billing.value.isCanceled).toBeUndefined()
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
    expect(subscription.session.problems.plans.value).toBe(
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
    expect(subscription.session.problems.plans.value).toBe('')
  })
})

describe('useSubscription purchase of a plan', () => {
  it('asks the payment page of the plan the person chose', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('pro')

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('pro', expect.any(String))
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

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('pro', expect.any(String))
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

    expect(client.changePlan).toHaveBeenCalledExactlyOnceWith('pro', expect.any(String))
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

const createStatusChange = (subscriptionChanges: number): StatusChange => ({
  status: {
    hasIdentity: true,
    isSyncChosen: true,
    isReachable: true,
    items: [],
    subscriptionChanges,
    catalogChanges: 0,
  },
  vaults: [],
})

const createStatus = () => ({
  change: shallowRef<StatusChange | undefined>(createStatusChange(0)),
  refresh: vi.fn<() => void>(),
})

describe('useSubscription on a subscription change from the status stream', () => {
  it('reads the subscription at once while a payment is awaited and ends the wait when it is active', async () => {
    const client = createClient([createResponse(), ACTIVE])
    const status = createStatus()
    const { subscription } = mountSubscription(client, createOpen(), { syncStatus: status })
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')

    status.change.value = createStatusChange(1)
    await vi.advanceTimersByTimeAsync(0)

    expect(client.getSubscription).toHaveBeenCalledTimes(2)
    expect(subscription.session.account.phase.value).toBe('active')
    expect(subscription.payment.waiting.value).toBe(false)
  })

  it('listens to the status again once the payment page opens', async () => {
    const status = createStatus()
    const { subscription } = mountSubscription(createClient([createResponse()]), createOpen(), {
      syncStatus: status,
    })
    await subscription.session.actions.load()
    expect(status.refresh).not.toHaveBeenCalled()

    await subscription.payment.startPurchase('plus')

    expect(status.refresh).toHaveBeenCalledOnce()
  })

  it('reads the subscription at once while a change of the plan is awaited', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    let answerChange: (answer: SubscriptionResponse) => void = () => undefined
    client.changePlan.mockReturnValue(
      new Promise<SubscriptionResponse>((resolve) => {
        answerChange = resolve
      }),
    )
    const status = createStatus()
    const { subscription } = mountSubscription(client, createOpen(), { syncStatus: status })
    await subscription.session.actions.load()

    const changed = subscription.session.actions.change('pro')
    status.change.value = createStatusChange(1)
    await vi.advanceTimersByTimeAsync(0)
    expect(client.getSubscription).toHaveBeenCalledTimes(2)
    answerChange(createResponse({ ...ACTIVE_ON_PLUS, plan: 'pro', quotaBytes: quotaOf('pro') }))
    await changed

    expect(subscription.offers.currentOffer.value?.id).toBe('pro')
  })

  it('reads the subscription again when the account changed while nothing is awaited', async () => {
    const client = createClient([ACTIVE_ON_PLUS, { ...ACTIVE_ON_PLUS, usedBytes: GIB }])
    const status = createStatus()
    const { subscription } = mountSubscription(client, createOpen(), { syncStatus: status })
    await subscription.session.actions.load()

    status.change.value = createStatusChange(1)
    await vi.advanceTimersByTimeAsync(0)

    expect(client.getSubscription).toHaveBeenCalledTimes(2)
    expect(subscription.session.account.usedBytes.value).toBe(GIB)
  })

  it('reads nothing when the first status arrives', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const status = { ...createStatus(), change: shallowRef<StatusChange | undefined>(undefined) }
    const { subscription } = mountSubscription(client, createOpen(), { syncStatus: status })
    await subscription.session.actions.load()

    status.change.value = createStatusChange(3)
    await vi.advanceTimersByTimeAsync(0)

    expect(client.getSubscription).toHaveBeenCalledOnce()
  })
})
