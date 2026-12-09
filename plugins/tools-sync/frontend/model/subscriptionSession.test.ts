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
