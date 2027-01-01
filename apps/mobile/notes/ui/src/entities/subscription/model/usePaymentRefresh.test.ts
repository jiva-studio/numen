/** When a failed payment is read again, over a subscription the test sets. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref, shallowRef } from 'vue'
import { flushPromises } from '@vue/test-utils'
import type { SubscriptionApi } from '../api/subscription'
import type { Subscription } from '../lib/subscription'
import type { SubscriptionRecord } from '../lib/subscriptionRecord'
import { usePaymentRefresh } from './usePaymentRefresh'

const createSubscription = (state: Subscription['state']): Subscription => ({
  planId: 'plus-year',
  date: '',
  usedBytes: 12.4 * 2 ** 30,
  quotaBytes: 20 * 2 ** 30,
  state,
  isCanceled: false,
  store: 'googlePlay',
})

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

async function wait(ms: number): Promise<void> {
  vi.advanceTimersByTime(ms)
  await flushPromises()
}

const scopes: ReturnType<typeof effectScope>[] = []

function openScreen(state: Subscription['state']) {
  const current = shallowRef<Subscription | null | undefined>(createSubscription(state))
  const known = shallowRef<SubscriptionRecord | undefined>({
    accountFingerprint: '3F2A 91C0',
    subscription: current.value,
    choice: undefined,
    plans: [],
  })
  const refresh = vi.fn(() => Promise.resolve(''))
  const isOpen = ref(true)
  const api: SubscriptionApi = {
    known,
    current,
    isConfirmed: ref(true),
    hasNoIdentity: ref(false),
    plans: ref([]),
    read: () => Promise.resolve(''),
    refresh,
    reloadForIdentity: () => undefined,
  }
  const scope = effectScope()
  scopes.push(scope)
  scope.run(() => usePaymentRefresh(api, () => isOpen.value))
  return { current, isOpen, refresh, scope }
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
})

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
  setVisibility('visible')
  vi.useRealTimers()
})

describe('usePaymentRefresh', () => {
  it.each(['paymentFailed', 'onHold'] as const)(
    'reads a subscription that is %s each minute until it is active',
    async (state) => {
      const { current, refresh } = openScreen(state)

      await wait(59_999)
      expect(refresh).not.toHaveBeenCalled()
      await wait(1)
      expect(refresh).toHaveBeenCalledTimes(1)
      await wait(60_000)
      expect(refresh).toHaveBeenCalledTimes(2)

      current.value = createSubscription('active')
      await wait(60_000)
      expect(refresh).toHaveBeenCalledTimes(2)
    },
  )

  it('starts the next minute after the read before it finished', async () => {
    const { refresh } = openScreen('onHold')
    let finish = (_problem: string): void => undefined
    refresh.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
    await wait(60_000)
    await wait(60_000)
    expect(refresh).toHaveBeenCalledTimes(1)

    finish('')
    await flushPromises()
    await wait(60_000)
    expect(refresh).toHaveBeenCalledTimes(2)
  })

  it('reads nothing while the app is hidden, and a minute after it is shown', async () => {
    const { refresh } = openScreen('paymentFailed')
    setVisibility('hidden')
    await wait(60_000)
    expect(refresh).not.toHaveBeenCalled()

    setVisibility('visible')
    await wait(60_000)
    expect(refresh).toHaveBeenCalledTimes(1)
  })

  it('reads nothing once its screen is closed', async () => {
    const { isOpen, refresh } = openScreen('paymentFailed')
    isOpen.value = false

    await wait(60_000)

    expect(refresh).not.toHaveBeenCalled()
  })

  it('reads nothing more when its screen is closed during a read', async () => {
    const { isOpen, refresh } = openScreen('paymentFailed')
    let finish = (_problem: string): void => undefined
    refresh.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
    await wait(60_000)

    isOpen.value = false
    finish('')
    await flushPromises()
    await wait(60_000)

    expect(refresh).toHaveBeenCalledTimes(1)
  })

  it('reads nothing once its scope is stopped', async () => {
    const { refresh, scope } = openScreen('paymentFailed')
    scope.stop()

    await wait(60_000)

    expect(refresh).not.toHaveBeenCalled()
  })
})
