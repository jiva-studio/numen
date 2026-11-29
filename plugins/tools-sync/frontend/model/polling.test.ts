import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPoller } from './polling'

afterEach(() => vi.useRealTimers())

describe('createPoller', () => {
  it('replaces a pending timer when runAgain is called twice and stops cleanly', async () => {
    vi.useFakeTimers()
    const onFail = vi.fn()
    const task = vi.fn(() => Promise.resolve())
    const poller = createPoller(1000, onFail)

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
    const poller = createPoller(1000, vi.fn())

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
    const poller = createPoller(500, onFail)

    poller.runAgain(() => Promise.reject(err))
    await vi.advanceTimersByTimeAsync(500)
    expect(onFail).toHaveBeenCalledWith(err)
  })
})
