import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { asValue } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
import { useSubscriptionSession } from './subscriptionSession'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

const NO_IDENTITY = {
  hasIdentity: false,
  isSyncChosen: false,
  phase: '',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
} as const

const createClient = (): SubscriptionClient =>
  ({
    getSubscription: vi.fn(() => Promise.resolve(NO_IDENTITY)),
    listPlans: vi.fn(() => Promise.resolve([])),
  }) as unknown as SubscriptionClient

describe('useSubscriptionSession', () => {
  it('keeps reading after a read that threw', async () => {
    const client = createClient()
    let pauses = 0
    const scope = effectScope()
    const session = scope.run(() =>
      useSubscriptionSession({
        client,
        openExternal: () => Promise.resolve(asValue(null)),
        refreshMs: { noIdentity: 1000, ready: null, unreachable: 1000 },
        onWake: () => () => undefined,
        isPaused: () => {
          pauses += 1
          if (pauses === 2) throw new Error('the check of the pause failed')
          return false
        },
      }),
    )
    if (session === undefined) throw new Error('the composable did not run')
    await session.actions.load()

    await vi.advanceTimersByTimeAsync(3000)

    expect(pauses).toBeGreaterThanOrEqual(4)
    expect(client.getSubscription).toHaveBeenCalledTimes(pauses - 1)
    scope.stop()
  })
})

describe('the plans opened while a read of the subscription is under way', () => {
  const NOT_CHOSEN = { ...NO_IDENTITY, hasIdentity: true, phase: 'active' } as const
  const CHOSEN = { ...NOT_CHOSEN, isSyncChosen: true } as const
  const PLAN = {
    id: 'basic',
    name: 'Basic',
    quotaBytes: 1_000,
    priceCents: 300,
    currency: 'EUR',
    period: 'month',
  } as const

  it('drops the answer of a read started before the plans were opened', async () => {
    let answerEarlyRead: (answer: typeof NOT_CHOSEN) => void = () => undefined
    const client = createClient()
    vi.mocked(client.getSubscription)
      .mockResolvedValueOnce(NOT_CHOSEN)
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            answerEarlyRead = resolve
          }),
      )
      .mockResolvedValue(CHOSEN)
    vi.mocked(client.listPlans).mockResolvedValue([PLAN])
    const scope = effectScope()
    const session = scope.run(() =>
      useSubscriptionSession({
        client,
        openExternal: () => Promise.resolve(asValue(null)),
        onWake: () => () => undefined,
      }),
    )
    if (session === undefined) throw new Error('the composable did not run')
    await session.actions.load()
    const earlyRead = session.actions.readIfReachable()

    await session.actions.openPlans()
    answerEarlyRead(NOT_CHOSEN)
    await earlyRead

    expect(session.account.billing.value.isSyncChosen).toBe(true)
    expect(session.account.plans.value).toStrictEqual([PLAN])
    scope.stop()
  })
})
