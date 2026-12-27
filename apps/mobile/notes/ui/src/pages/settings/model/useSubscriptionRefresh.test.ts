/** When a return to the app reads the subscription. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { browserTimer } from '@numen/mobile-ui'
import { useSubscriptionRefresh } from './useSubscriptionRefresh'

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

function returnToApp(): void {
  setVisibility('hidden')
  setVisibility('visible')
}

let scope = effectScope()
const load = vi.fn(() => Promise.resolve())

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  load.mockClear()
  scope = effectScope()
  scope.run(() => useSubscriptionRefresh(load, browserTimer))
})

afterEach(() => {
  scope.stop()
  setVisibility('visible')
  vi.useRealTimers()
})

describe('useSubscriptionRefresh', () => {
  it('reads on a return to the app and once more 10 seconds later', () => {
    expect(load).not.toHaveBeenCalled()

    returnToApp()
    vi.advanceTimersByTime(9_999)
    expect(load).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(1)
    expect(load).toHaveBeenCalledTimes(2)

    vi.advanceTimersByTime(60_000)
    expect(load).toHaveBeenCalledTimes(2)
  })

  it('reads once more only after the last return', () => {
    returnToApp()
    vi.advanceTimersByTime(5_000)
    returnToApp()
    expect(load).toHaveBeenCalledTimes(2)

    vi.advanceTimersByTime(9_999)
    expect(load).toHaveBeenCalledTimes(2)
    vi.advanceTimersByTime(1)
    expect(load).toHaveBeenCalledTimes(3)
  })

  it('reads nothing more once its scope is stopped', () => {
    returnToApp()
    scope.stop()

    vi.advanceTimersByTime(10_000)
    returnToApp()
    vi.advanceTimersByTime(10_000)

    expect(load).toHaveBeenCalledTimes(1)
  })
})
