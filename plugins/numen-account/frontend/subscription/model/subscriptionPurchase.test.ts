import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { asFailure } from '@numen/plugin-sdk'
import {
  ACTIVE,
  ACTIVE_ON_LIGHT,
  CHECKOUT_URL,
  createClient,
  createFailure,
  mountSubscription,
  type OpenExternal,
} from '../testing/subscriptionModel'
import { GIB, createResponse } from '../testing/subscriptionCard'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

const NOT_SEEN = 'The payment is not seen yet. Open this page again after you pay.'

describe('useSubscription startPurchase', () => {
  it('opens the payment page in the system browser and waits for the payment', async () => {
    const { subscription, openExternal } = mountSubscription(createClient([createResponse()]))
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('light')

    expect(openExternal).toHaveBeenCalledExactlyOnceWith(CHECKOUT_URL)
    expect(subscription.payment.waiting.value).toBe(true)
  })

  it('asks the server every 3 seconds and ends when the phase is active', async () => {
    const client = createClient([createResponse(), createResponse(), createResponse(), ACTIVE])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('light')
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
    const canceled = createResponse({ ...ACTIVE_ON_LIGHT, isCanceled: true })
    const client = createClient([canceled, canceled, ACTIVE_ON_LIGHT])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('light')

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
    await subscription.payment.startPurchase('light')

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
    await subscription.payment.startPurchase('light')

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

    const bought = subscription.payment.startPurchase('light')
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
    await subscription.payment.startPurchase('light')

    await vi.advanceTimersByTimeAsync(599_000)

    expect(subscription.payment.waiting.value).toBe(true)
    expect(subscription.session.problem.value).toBe('')
  })

  it('stops asking the server when the view is removed', async () => {
    const client = createClient([createResponse()])
    const { subscription, wrapper } = mountSubscription(client)
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('light')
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

    await subscription.payment.startPurchase('light')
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
      createFailure('failed_precondition', 'the account server does not sell subscriptions'),
    )
    const { subscription, openExternal } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('light')

    expect(subscription.session.problem.value).toContain(
      'the account server does not sell subscriptions',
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

    await subscription.payment.startPurchase('light')

    expect(subscription.session.account.phase.value).toBe('active')
    expect(subscription.offers.canBuy.value).toBe(false)
    expect(openExternal).not.toHaveBeenCalled()
  })
})

describe('useSubscription purchase of a plan', () => {
  it('asks the payment page of the plan the person chose', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('plus')

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plus', expect.any(String))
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

    const first = subscription.payment.startPurchase('plus')
    expect(subscription.payment.starting.value).toBe(true)
    await subscription.payment.startPurchase('light')
    openCheckout(CHECKOUT_URL)
    await first

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plus', expect.any(String))
    expect(subscription.payment.starting.value).toBe(false)
    expect(subscription.payment.waiting.value).toBe(true)
  })
})

describe('useSubscription change of the plan', () => {
  it('asks the server to change the plan and shows the new plan at once', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    const { subscription, openExternal } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('plus')

    expect(client.changePlan).toHaveBeenCalledExactlyOnceWith('plus', expect.any(String))
    expect(subscription.summary.planLine.value).toBe('Plus, $15 / month, billed monthly')
    expect(subscription.offers.currentOffer.value?.id).toBe('plus')
    expect(openExternal).not.toHaveBeenCalled()
    expect(subscription.payment.waiting.value).toBe(false)
  })

  it('shows the problem and keeps the plan when the server refuses the change', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    client.changePlan.mockRejectedValue(
      createFailure('unavailable', 'Could not reach the account server'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('plus')

    expect(subscription.session.problem.value).toContain('Could not reach the account server')
    expect(subscription.summary.planLine.value).toBe('Light, $10 / month, billed monthly')
  })

  it('shows the refusal and reads the subscription again when the server says the plan is the plan of the identity', async () => {
    const client = createClient([
      ACTIVE_ON_LIGHT,
      createResponse({ ...ACTIVE_ON_LIGHT, plan: 'plus', quotaBytes: 250 * GIB }),
    ])
    client.changePlan.mockRejectedValue(
      createFailure('already_exists', 'the account has this plan already'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('plus')

    expect(subscription.summary.planLine.value).toBe('Plus, $15 / month, billed monthly')
    expect(subscription.session.problem.value).toBe('the account has this plan already')
  })

  it('shows the refusal and reads the subscription again when the server says there is no active subscription', async () => {
    const client = createClient([
      ACTIVE_ON_LIGHT,
      createResponse({ phase: 'grace', plan: 'light', quotaBytes: 100 * GIB }),
    ])
    client.changePlan.mockRejectedValue(
      createFailure('failed_precondition', 'the account has no active subscription to change'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('plus')

    expect(subscription.session.account.phase.value).toBe('grace')
    expect(subscription.offers.changeOffers.value).toStrictEqual([])
    expect(subscription.session.problem.value).toBe(
      'the account has no active subscription to change',
    )
  })

  it('shows the refusal and keeps the plan when the server sells no subscriptions', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    client.changePlan.mockRejectedValue(
      createFailure('failed_precondition', 'the account server does not sell subscriptions'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('plus')

    expect(subscription.session.problem.value).toBe(
      'the account server does not sell subscriptions',
    )
    expect(subscription.summary.planLine.value).toBe('Light, $10 / month, billed monthly')
  })
})
