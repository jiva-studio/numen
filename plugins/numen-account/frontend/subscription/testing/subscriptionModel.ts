/** The subscription of the card over a made-up account server that answers in the order given. */
import { vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { asValue, ReportedError, type PluginContext } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
import { useSubscription } from '../model/subscription'
import { GIB, createResponse, type SubscriptionResponse } from './subscriptionCard'

const NOW = new Date('2026-11-23T12:00:00Z')

export const CHECKOUT_URL = 'https://pay.example/checkout/abc'

export const PORTAL_URL = 'http://127.0.0.1:8787/portal/'

export const ACTIVE = createResponse({
  phase: 'active',
  role: 'owner',
  actions: ['changePlan', 'openBillingPortal'],
  periodEndAt: '2026-12-23T12:00:00Z',
  writesEndAt: '2026-12-30T12:00:00Z',
  deleteAt: '2027-02-28T12:00:00Z',
})

export const PLANS = [
  {
    id: 'basic',
    name: 'Basic',
    quotaBytes: 10 * GIB,
    priceCents: 500,
    currency: 'USD',
    period: 'month',
  },
  {
    id: 'light',
    name: 'Light',
    quotaBytes: 100 * GIB,
    priceCents: 1000,
    currency: 'USD',
    period: 'month',
  },
  {
    id: 'plus',
    name: 'Plus',
    quotaBytes: 250 * GIB,
    priceCents: 1500,
    currency: 'USD',
    period: 'month',
  },
] as const

export const getQuota = (plan: string): number =>
  PLANS.find((one) => one.id === plan)?.quotaBytes ?? 0

export const ACTIVE_ON_LIGHT = createResponse({
  phase: 'active',
  role: 'owner',
  actions: ['changePlan', 'openBillingPortal'],
  periodEndAt: '2026-12-23T12:00:00Z',
  plan: 'light',
  quotaBytes: 100 * GIB,
  usedBytes: 2 * GIB,
})

export const createFailure = (code: string, message: string): Error =>
  Object.assign(new ReportedError(message), { code })

export const createClient = (answers: readonly SubscriptionResponse[]) => {
  let read = 0
  return {
    getSubscription: vi.fn<SubscriptionClient['getSubscription']>(() => {
      const answer = answers.at(Math.min(read, answers.length - 1))
      read += 1
      return Promise.resolve(answer ?? createResponse())
    }),
    listPlans: vi.fn<SubscriptionClient['listPlans']>(() => Promise.resolve(PLANS)),
    changePlan: vi.fn<SubscriptionClient['changePlan']>((plan) =>
      Promise.resolve(createResponse({ ...ACTIVE_ON_LIGHT, plan, quotaBytes: getQuota(plan) })),
    ),
    createCheckout: vi.fn<SubscriptionClient['createCheckout']>(() =>
      Promise.resolve(CHECKOUT_URL),
    ),
    linkSubscription: vi.fn<SubscriptionClient['linkSubscription']>(() =>
      Promise.resolve({ subscription: ACTIVE_ON_LIGHT }),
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

export type OpenExternal = PluginContext['identity']['openExternal']

export const createOpen = () => vi.fn<OpenExternal>(() => Promise.resolve(asValue(null)))

const NEVER_MS = 2 ** 30

export const NEVER = { noIdentity: NEVER_MS, ready: NEVER_MS, unreachable: NEVER_MS }

export const mountSubscription = (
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
