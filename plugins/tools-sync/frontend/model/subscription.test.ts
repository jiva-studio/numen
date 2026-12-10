import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { asValue, formatErrorMessage, ReportedError, type PluginContext } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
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

  it('shows no subscription at once when the status says the identity was deleted', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const hasIdentity = ref<boolean | undefined>(true)
    const { subscription } = mountSubscription(client, createOpen(), {
      hasIdentity: () => hasIdentity.value,
    })
    await subscription.session.actions.load()
    client.getSubscription.mockImplementation(() => new Promise(() => undefined))

    hasIdentity.value = false
    await nextTick()

    expect(subscription.session.account.status.value).toBe('noIdentity')
    expect(subscription.session.account.phase.value).toBe('')
    expect(subscription.session.account.plan.value).toBe('')
    expect(subscription.session.account.usedBytes.value).toBe(0)
    expect(subscription.session.account.plans.value).toStrictEqual([])
  })

  it('drops the subscription of the deleted identity that a read asked before the deletion', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const hasIdentity = ref<boolean | undefined>(true)
    const { subscription } = mountSubscription(client, createOpen(), {
      hasIdentity: () => hasIdentity.value,
    })
    await subscription.session.actions.load()
    let answerOldRead: (answer: SubscriptionResponse) => void = () => undefined
    client.getSubscription
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            answerOldRead = resolve
          }),
      )
      .mockResolvedValue(NO_IDENTITY)
    const oldRead = subscription.session.actions.load()

    hasIdentity.value = false
    await nextTick()
    answerOldRead(ACTIVE_ON_PLUS)
    await oldRead
    await flushPromises()

    expect(subscription.session.account.status.value).toBe('noIdentity')
    expect(subscription.session.account.plan.value).toBe('')
  })

  it('reads the identity made after the deletion without the subscription of the deleted one', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const hasIdentity = ref<boolean | undefined>(true)
    const { subscription } = mountSubscription(client, createOpen(), {
      hasIdentity: () => hasIdentity.value,
    })
    await subscription.session.actions.load()
    client.getSubscription.mockResolvedValue(NO_IDENTITY)
    hasIdentity.value = false
    await nextTick()
    await flushPromises()
    client.getSubscription.mockResolvedValue(createResponse({ isSyncChosen: false, phase: '' }))

    hasIdentity.value = true
    await nextTick()
    await flushPromises()

    expect(subscription.session.account.status.value).toBe('ready')
    expect(subscription.session.account.billing.value.isSyncChosen).toBe(false)
    expect(subscription.session.account.plan.value).toBe('')
    expect(subscription.session.account.usedBytes.value).toBe(0)
    expect(subscription.session.account.plans.value).toStrictEqual([])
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

describe('useSubscription run', () => {
  it('shows what an action failed with as the problem of the card', async () => {
    const { subscription } = mountSubscription(createClient([ACTIVE]))
    const failure = createFailure('unavailable', 'Could not reach the sync server')

    subscription.run(() => Promise.reject(failure))
    await vi.advanceTimersByTimeAsync(0)

    expect(subscription.session.problem.value).toBe(formatErrorMessage(failure))
    expect(subscription.session.problem.value).not.toBe('')
  })

  it('leaves the problem empty when the action succeeds or has nothing to do', async () => {
    const { subscription } = mountSubscription(createClient([ACTIVE]))

    subscription.run(() => Promise.resolve())
    subscription.run(() => undefined)
    await vi.advanceTimersByTimeAsync(0)

    expect(subscription.session.problem.value).toBe('')
  })
})

describe('useSubscription follows the server without a timer while it is ready', () => {
  it('reads the subscription once when the card opens', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    const { subscription } = mountSubscription(client, createOpen(), {
      refreshMs: undefined,
      onWake: () => () => undefined,
    })
    await subscription.session.actions.load()

    await vi.advanceTimersByTimeAsync(30 * 60_000)

    expect(client.getSubscription).toHaveBeenCalledTimes(1)
  })

  it('reads again when the window is shown again, at most once in ten seconds', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    let time = 0
    let wake = (): void => undefined
    const { subscription } = mountSubscription(client, createOpen(), {
      refreshMs: undefined,
      getTime: () => time,
      onWake: (listener) => {
        wake = listener
        return () => undefined
      },
    })
    await subscription.session.actions.load()

    time = 5000
    wake()
    await vi.advanceTimersByTimeAsync(0)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)

    time = 11_000
    wake()
    await vi.advanceTimersByTimeAsync(0)
    expect(client.getSubscription).toHaveBeenCalledTimes(2)
  })

  it('asks for the plans once while the server sells none', async () => {
    const client = createClient([createResponse()])
    client.listPlans.mockResolvedValue([])
    const { subscription } = mountSubscription(client, createOpen(), {
      refreshMs: { ...NEVER, ready: 1000 },
    })
    await subscription.session.actions.load()

    await vi.advanceTimersByTimeAsync(5000)

    expect(client.getSubscription.mock.calls.length).toBeGreaterThan(1)
    expect(client.listPlans).toHaveBeenCalledTimes(1)
  })
})

describe('useSubscription when the read fails', () => {
  it('says why the subscription could not be read, not that the server is away', async () => {
    const client = createClient([createResponse()])
    client.getSubscription.mockRejectedValue(
      createFailure('failed_precondition', 'This device was revoked'),
    )
    const { subscription } = mountSubscription(client)

    await subscription.session.actions.load()

    expect(subscription.session.account.status.value).toBe('failed')
    expect(subscription.summary.view.value.text).toBe(
      'The subscription could not be read: This device was revoked',
    )
  })

  it('says the server is away only when it did not answer', async () => {
    const client = createClient([createResponse()])
    client.getSubscription.mockRejectedValue(createFailure('unavailable', 'no answer'))
    const { subscription } = mountSubscription(client)

    await subscription.session.actions.load()

    expect(subscription.session.account.status.value).toBe('unreachable')
    expect(subscription.summary.view.value.text).toBe('The sync server is not available.')
  })
})

describe('useSubscription runs one operation at a time for the server it was made for', () => {
  const followSettings = () => {
    const server = { notify: (_address: string): void => undefined }
    const settings = {
      get: <T>() => 'https://sync.numen.md' as T,
      onChange: <T>(_key: string, handler: (value: T) => void) => {
        server.notify = handler as (address: string) => void
        return { dispose: () => undefined }
      },
    }
    return { server, settings }
  }

  it('changes the plan once when the person picks a plan twice before the server answers', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    let answer!: (state: SubscriptionResponse) => void
    client.changePlan.mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve
      }),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const first = subscription.session.actions.change('pro')
    const second = subscription.session.actions.change('pro')
    answer(createResponse({ ...ACTIVE_ON_PLUS, plan: 'pro', quotaBytes: quotaOf('pro') }))
    await Promise.all([first, second])

    expect(client.changePlan).toHaveBeenCalledTimes(1)
  })

  it('shows no failure of the old server once the server setting changed', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    let refuse!: (failure: unknown) => void
    client.changePlan.mockReturnValueOnce(
      new Promise((_resolve, reject) => {
        refuse = reject
      }),
    )
    const { server, settings } = followSettings()
    const { subscription } = mountSubscription(client, createOpen(), { settings })
    await subscription.session.actions.load()

    const pending = subscription.session.actions.change('pro')
    server.notify('http://127.0.0.1:8787')
    await vi.advanceTimersByTimeAsync(0)
    refuse(createFailure('internal', 'the payment provider did not answer'))
    await pending

    expect(subscription.session.problem.value).toBe('')
  })

  it('stops waiting for the payment and opens no payment page of the old server when the server setting changes', async () => {
    const client = createClient([createResponse()])
    let checkout!: (url: string) => void
    client.createCheckout.mockReturnValueOnce(
      new Promise((resolve) => {
        checkout = resolve
      }),
    )
    const { server, settings } = followSettings()
    const { subscription, openExternal } = mountSubscription(client, createOpen(), { settings })
    await subscription.session.actions.load()

    const pending = subscription.payment.startPurchase('plus')
    server.notify('http://127.0.0.1:8787')
    await vi.advanceTimersByTimeAsync(0)
    checkout(CHECKOUT_URL)
    await pending

    expect(openExternal).not.toHaveBeenCalled()
    expect(subscription.payment.waiting.value).toBe(false)
    expect(subscription.payment.starting.value).toBe(false)
  })

  it('ends the wait for a payment begun on the old server when the server setting changes', async () => {
    const client = createClient([createResponse()])
    const { server, settings } = followSettings()
    const { subscription } = mountSubscription(client, createOpen(), {
      settings,
      pollEveryMs: 3000,
    })
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')
    expect(subscription.payment.waiting.value).toBe(true)

    server.notify('http://127.0.0.1:8787')
    await vi.advanceTimersByTimeAsync(0)

    expect(subscription.payment.waiting.value).toBe(false)
  })

  it('asks the server about the payment less often the longer the payment takes', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client, createOpen(), { pollEveryMs: 3000 })
    await subscription.session.actions.load()
    await subscription.payment.startPurchase('plus')
    const before = client.getSubscription.mock.calls.length

    await vi.advanceTimersByTimeAsync(60_000)

    expect(client.getSubscription.mock.calls.length - before).toBeLessThanOrEqual(6)
    expect(subscription.payment.waiting.value).toBe(true)
  })
})

describe('useSubscription names each action of the person with one request id', () => {
  it('sends the plan change the person tries again after a failure with the same request id', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    client.changePlan.mockRejectedValueOnce(unreachableServer())
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('pro')
    await subscription.session.actions.change('pro')
    await subscription.session.actions.change('basic')

    const [failed, retried, next] = client.changePlan.mock.calls
    expect(retried).toStrictEqual(failed)
    expect(next?.[1]).not.toBe(failed?.[1])
  })

  it('sends a plan change the person picks again after another change succeeded with a new request id', async () => {
    const client = createClient([ACTIVE_ON_PLUS])
    client.changePlan.mockRejectedValueOnce(unreachableServer())
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.change('pro')
    await subscription.session.actions.change('basic')
    await subscription.session.actions.change('pro')

    const [failed, , picked] = client.changePlan.mock.calls
    expect(picked?.[0]).toBe('pro')
    expect(picked?.[1]).not.toBe(failed?.[1])
  })

  it('sends the release the person tries again after a failure with the same request id', async () => {
    const member = createResponse({ ...ACTIVE, role: 'member', actions: ['unlink'] })
    const client = createClient([member])
    client.unlinkSubscription.mockRejectedValueOnce(unreachableServer())
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.unlink()
    await subscription.session.actions.unlink()

    const [failed, retried] = client.unlinkSubscription.mock.calls
    expect(retried).toStrictEqual(failed)
    expect(failed?.[0]).toMatch(/^[A-Za-z0-9_-]{1,64}$/)
  })

  it('sends a release after a key was linked with a new request id', async () => {
    const member = createResponse({ ...ACTIVE, role: 'member', actions: ['unlink'] })
    const client = createClient([member])
    client.unlinkSubscription.mockRejectedValueOnce(unreachableServer())
    client.linkSubscription.mockResolvedValueOnce({ subscription: member })
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.session.actions.unlink()
    await subscription.session.key.link('NUMEN-FAMILY-KEY')
    await subscription.session.actions.unlink()

    const [failed, afterLink] = client.unlinkSubscription.mock.calls
    expect(client.linkSubscription).toHaveBeenCalledOnce()
    expect(afterLink?.[0]).not.toBe(failed?.[0])
  })

  it('sends the purchase the person tries again after a failure with the same request id and a new purchase with a new one', async () => {
    const client = createClient([createResponse()])
    client.createCheckout.mockRejectedValueOnce(unreachableServer())
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    await subscription.payment.startPurchase('plus')
    await subscription.payment.startPurchase('plus')
    subscription.payment.cancel()
    await subscription.payment.startPurchase('plus')

    const [failed, retried, next] = client.createCheckout.mock.calls
    expect(retried).toStrictEqual(failed)
    expect(next?.[1]).not.toBe(failed?.[1])
  })
})

function unreachableServer(): Error {
  return createFailure('unavailable', 'Could not reach the sync server')
}
