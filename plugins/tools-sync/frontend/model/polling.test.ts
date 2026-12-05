import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'

afterEach(() => vi.useRealTimers())

describe('createPoller', () => {
  it('replaces a pending timer when runAgain is called twice and stops cleanly', async () => {
    vi.useFakeTimers()
    const onFail = vi.fn()
    const task = vi.fn(() => Promise.resolve())
    const poller = createPoller({ timer: GLOBAL_TIMER, delayMs: 1000, onFail })

    poller.runAgain(task)
    poller.runAgain(task)
    await vi.advanceTimersByTimeAsync(1000)
    expect(task).toHaveBeenCalledTimes(1)

    poller.stop()
    poller.runAgain(task)
    await vi.advanceTimersByTimeAsync(5000)
    expect(task).toHaveBeenCalledTimes(1)
  })

  it('gives up on the fifth consecutive failure, stops scheduling, and resets on success', async () => {
    vi.useFakeTimers()
    const task = vi.fn(() => Promise.resolve())
    const poller = createPoller({ timer: GLOBAL_TIMER, delayMs: 1000, onFail: vi.fn() })

    expect(poller.countFailure()).toBe(false)
    expect(poller.countFailure()).toBe(false)
    expect(poller.countFailure()).toBe(false)
    expect(poller.countFailure()).toBe(false)

    poller.countSuccess()
    expect(poller.countFailure()).toBe(false)
    expect(poller.countFailure()).toBe(false)
    expect(poller.countFailure()).toBe(false)
    expect(poller.countFailure()).toBe(false)

    poller.runAgain(task)
    expect(poller.countFailure()).toBe(true)

    await vi.advanceTimersByTimeAsync(5000)
    expect(task).not.toHaveBeenCalled()

    poller.runAgain(task)
    await vi.advanceTimersByTimeAsync(5000)
    expect(task).not.toHaveBeenCalled()
  })

  it('forwards rejected tasks to onFail', async () => {
    vi.useFakeTimers()
    const onFail = vi.fn()
    const err = new Error('boom')
    const poller = createPoller({ timer: GLOBAL_TIMER, delayMs: 500, onFail })

    poller.runAgain(() => Promise.reject(err))
    await vi.advanceTimersByTimeAsync(500)
    expect(onFail).toHaveBeenCalledWith(err)
  })

  it('waits with the timer it is given', () => {
    const waits: number[] = []
    const timer: Timer = {
      set: (_run, delayMs) => {
        waits.push(delayMs)
        return setTimeout(() => undefined, 0)
      },
      clear: (handle) => clearTimeout(handle),
    }
    const poller = createPoller({ timer, delayMs: () => waits.length * 100 + 100, onFail: vi.fn() })

    poller.runAgain(() => Promise.resolve())
    poller.runAgain(() => Promise.resolve())
    poller.stop()

    expect(waits).toStrictEqual([100, 200])
  })

  it('runs at once on start, and again after a stop', async () => {
    vi.useFakeTimers()
    const task = vi.fn(() => Promise.resolve())
    const poller = createPoller({ timer: GLOBAL_TIMER, delayMs: 1000, onFail: vi.fn() })

    poller.start(task, true)
    expect(task).toHaveBeenCalledTimes(1)
    poller.stop()
    poller.start(task)
    await vi.advanceTimersByTimeAsync(1000)

    expect(task).toHaveBeenCalledTimes(2)
  })

  it('stops at its limit and says so, and not after a stop before the limit', async () => {
    vi.useFakeTimers()
    const onReached = vi.fn()
    const task = vi.fn(() => Promise.resolve())
    const poller = createPoller({
      timer: GLOBAL_TIMER,
      delayMs: 1000,
      onFail: vi.fn(),
      limit: { afterMs: 2500, onReached },
    })

    poller.start(task)
    await vi.advanceTimersByTimeAsync(1000)
    poller.runAgain(task)
    await vi.advanceTimersByTimeAsync(1000)
    poller.runAgain(task)
    await vi.advanceTimersByTimeAsync(1500)
    expect(onReached).toHaveBeenCalledTimes(1)
    expect(task).toHaveBeenCalledTimes(2)

    poller.start(task)
    poller.stop()
    await vi.advanceTimersByTimeAsync(5000)
    expect(onReached).toHaveBeenCalledTimes(1)
  })
})
