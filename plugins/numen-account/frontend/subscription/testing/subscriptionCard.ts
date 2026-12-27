/** The account server of the subscription card, made up: its plans, its answers and the props over it. */
import { asValue } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'

export type SubscriptionResponse = Awaited<ReturnType<SubscriptionClient['getSubscription']>>

const NOW = new Date('2026-11-23T12:00:00Z')

export const GIB = 2 ** 30

const createPlans = (id: string, name: string, gigabytes: number, cents: readonly number[]) => [
  {
    id,
    name,
    quotaBytes: gigabytes * GIB,
    priceCents: cents[0] ?? 0,
    currency: 'USD',
    period: 'month' as const,
  },
  {
    id: `${id}-yearly`,
    name,
    quotaBytes: gigabytes * GIB,
    priceCents: cents[1] ?? 0,
    currency: 'USD',
    period: 'year' as const,
  },
]

const PLANS = [
  ...createPlans('light', 'Numen Light', 2, [500, 4800]).map((plan) => ({
    ...plan,
    usageMultiple: 1,
  })),
  ...createPlans('plus', 'Numen Plus', 20, [1200, 12000]).map((plan) => ({
    ...plan,
    isRecommended: true,
    usageMultiple: 5,
  })),
  ...createPlans('max', 'Numen Max', 100, [2500, 24000]).map((plan) => ({
    ...plan,
    usageMultiple: 10,
    isChargedNow: true,
  })),
  ...createPlans('ultra', 'Numen Ultra', 250, [5000, 48000]).map((plan) => ({
    ...plan,
    usageMultiple: 20,
    isChargedNow: true,
  })),
]

export const createResponse = (
  patch: Partial<SubscriptionResponse> = {},
): SubscriptionResponse => ({
  hasIdentity: true,
  isChosen: true,
  phase: 'none',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
  ...patch,
})

const LINKED = createResponse({
  phase: 'active',
  role: 'member',
  actions: ['unlink'],
  periodEndAt: '2026-12-23T12:00:00Z',
  plan: 'plus',
  quotaBytes: 20 * GIB,
})

/** The props of the card over a server that gives `answer` and links a key by `link`. */
export const createArgs = (
  answer: () => Promise<SubscriptionResponse>,
  link: SubscriptionClient['linkSubscription'] = () => Promise.resolve({ subscription: LINKED }),
) => ({
  client: {
    getSubscription: answer,
    listPlans: () => Promise.resolve(PLANS),
    changePlan: (plan: string) =>
      Promise.resolve(createResponse({ phase: 'active', plan, quotaBytes: 20 * GIB })),
    createCheckout: () => Promise.resolve('https://pay.example/checkout/abc'),
    linkSubscription: link,
    unlinkSubscription: () => Promise.resolve(createResponse({})),
    resumeSubscription: () => Promise.resolve(createResponse({})),
    createPortalSession: () => Promise.resolve('https://portal.example/session/1'),
  },
  openExternal: () => Promise.resolve(asValue(null)),
  now: () => NOW,
})
