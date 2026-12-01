import { effectScope, nextTick, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { useDelayedOpen, type Timer } from './opening'

const createFakeTimer = () => {
  const scheduled: Array<{ delayMs: number; run: () => void; cancel: ReturnType<typeof vi.fn> }> =
    []
  const timer: Timer = {
    start: (delayMs, run) => {
      const cancel = vi.fn()
      scheduled.push({ delayMs, run, cancel })
      return cancel
    },
  }
  return { timer, scheduled }
}

describe('useDelayedOpen', () => {
  it('opens immediately when already ready', () => {
    const isReady = ref(true)
    const { timer, scheduled } = createFakeTimer()
    const onOpen = vi.fn()
    const scope = effectScope()
    const delayed = scope.run(() => useDelayedOpen(isReady, timer, onOpen))!

    delayed.request()

    expect(onOpen).toHaveBeenCalledTimes(1)
    expect(delayed.isOpen.value).toBe(true)
    expect(delayed.isWaiting.value).toBe(false)
    expect(scheduled).toHaveLength(0)
    scope.stop()
  })

  it('waits until ready, shows spinner after delay, cancels timers, and opens', async () => {
    const isReady = ref(false)
    const { timer, scheduled } = createFakeTimer()
    const onOpen = vi.fn()
    const scope = effectScope()
    const delayed = scope.run(() => useDelayedOpen(isReady, timer, onOpen))!

    delayed.request()
    expect(delayed.isWaiting.value).toBe(true)
    expect(delayed.isOpen.value).toBe(false)
    expect(scheduled).toHaveLength(2)

    scheduled[0]!.run()
    expect(delayed.isSpinnerShown.value).toBe(true)

    isReady.value = true
    await nextTick()

    expect(onOpen).toHaveBeenCalledTimes(1)
    expect(delayed.isOpen.value).toBe(true)
    expect(delayed.isWaiting.value).toBe(false)
    expect(delayed.isSpinnerShown.value).toBe(false)
    expect(scheduled[0]!.cancel).toHaveBeenCalledTimes(1)
    expect(scheduled[1]!.cancel).toHaveBeenCalledTimes(1)
    scope.stop()
  })

  it('does not open when becoming ready while not waiting', async () => {
    const isReady = ref(false)
    const { timer } = createFakeTimer()
    const onOpen = vi.fn()
    const scope = effectScope()
    const delayed = scope.run(() => useDelayedOpen(isReady, timer, onOpen))!

    isReady.value = true
    await nextTick()

    expect(onOpen).not.toHaveBeenCalled()
    expect(delayed.isOpen.value).toBe(false)
    scope.stop()
  })

  it('closes an open or waiting list and cancels timers on close or scope dispose', () => {
    const isReady = ref(false)
    const { timer, scheduled } = createFakeTimer()
    const onOpen = vi.fn()
    const scope = effectScope()
    const delayed = scope.run(() => useDelayedOpen(isReady, timer, onOpen))!

    delayed.request()
    delayed.close()
    expect(delayed.isWaiting.value).toBe(false)
    expect(delayed.isOpen.value).toBe(false)
    expect(scheduled[0]!.cancel).toHaveBeenCalledTimes(1)
    expect(scheduled[1]!.cancel).toHaveBeenCalledTimes(1)

    isReady.value = true
    delayed.request()
    expect(delayed.isOpen.value).toBe(true)
    delayed.close()
    expect(delayed.isOpen.value).toBe(false)

    isReady.value = false
    delayed.request()
    scope.stop()
    expect(scheduled[2]!.cancel).toHaveBeenCalledTimes(1)
    expect(scheduled[3]!.cancel).toHaveBeenCalledTimes(1)
  })
})
