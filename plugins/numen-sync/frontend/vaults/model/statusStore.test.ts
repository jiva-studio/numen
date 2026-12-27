import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { NOT_STARTED, type ApiError } from '@numen/plugin-sdk'
import { REQUIREMENT_UNMET } from '../../api/call'
import type { StatusChange, StatusClient } from '../api/vaults'
import { createStatusStore, type Visibility } from './statusStore'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

const answer = (isReachable: boolean): StatusChange => ({
  status: {
    hasIdentity: true,
    isSyncChosen: true,
    isReachable,
    stopReason: '',
    subscriptionChanges: 0,
    catalogChanges: 0,
  },
  phase: isReachable ? 'synced' : 'waiting',
  vaults: [],
})

const createBackend = () => {
  const opened: { send(change: StatusChange): void; end(failure: ApiError | null): void }[] = []
  const signals: AbortSignal[] = []
  const watchStatus: StatusClient['watchStatus'] = async function* (signal) {
    signals.push(signal)
    const queue: (StatusChange | { failure: ApiError | null })[] = []
    let wake = (): void => undefined
    opened.push({
      send: (change) => {
        queue.push(change)
        wake()
      },
      end: (failure) => {
        queue.push({ failure })
        wake()
      },
    })
    signal.addEventListener('abort', () => wake())
    for (;;) {
      if (signal.aborted) throw new DOMException('aborted', 'AbortError')
      const next = queue.shift()
      if (next === undefined) {
        await new Promise<void>((resolve) => (wake = resolve))
        continue
      }
      if ('failure' in next) return next.failure
      yield next
    }
  }
  return { client: { watchStatus }, opened, signals }
}

const createVisibility = () => {
  let isVisible = true
  let listener = (): void => undefined
  const visibility: Visibility = {
    isVisible: () => isVisible,
    onChange: (next) => {
      listener = next
      return () => undefined
    },
  }
  return {
    visibility,
    set: (next: boolean) => {
      isVisible = next
      listener()
    },
  }
}

const settle = () => vi.advanceTimersByTimeAsync(0)

describe('the status store of the window', () => {
  it('holds each status the stream sends', async () => {
    const backend = createBackend()
    const store = createStatusStore({
      client: backend.client,
      visibility: createVisibility().visibility,
    })
    store.start()
    await settle()

    backend.opened[0]?.send(answer(true))
    await settle()
    expect(store.change.value?.status.isReachable).toBe(true)

    backend.opened[0]?.send(answer(false))
    await settle()
    expect(store.change.value?.status.isReachable).toBe(false)
    store.stop()
  })

  it('reads a backend that does not run as not chosen, and listens again after 30 seconds', async () => {
    const backend = createBackend()
    const store = createStatusStore({
      client: backend.client,
      visibility: createVisibility().visibility,
    })
    store.start()
    await settle()

    backend.opened[0]?.end({ code: NOT_STARTED, message: 'not started' })
    await settle()
    expect(store.change.value?.status).toMatchObject({ hasIdentity: true, isSyncChosen: false })

    await vi.advanceTimersByTimeAsync(29_999)
    expect(backend.opened).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(backend.opened).toHaveLength(2)
    store.stop()
  })

  it('reads a device without an identity from the refused stream', async () => {
    const backend = createBackend()
    const store = createStatusStore({
      client: backend.client,
      visibility: createVisibility().visibility,
    })
    store.start()
    await settle()

    backend.opened[0]?.end({ code: REQUIREMENT_UNMET, message: 'no identity' })
    await settle()

    expect(store.change.value?.status.hasIdentity).toBe(false)
    store.stop()
  })

  it('reads the identity made after a refused stream within 5 seconds', async () => {
    const backend = createBackend()
    const store = createStatusStore({
      client: backend.client,
      visibility: createVisibility().visibility,
    })
    store.start()
    await settle()
    backend.opened[0]?.end({ code: REQUIREMENT_UNMET, message: 'no identity' })
    await settle()

    await vi.advanceTimersByTimeAsync(5000)
    backend.opened[1]?.end({ code: NOT_STARTED, message: 'not started' })
    await settle()

    expect(store.change.value?.status.hasIdentity).toBe(true)
    store.stop()
  })

  it('keeps the last status after another failure and listens again after 5 seconds', async () => {
    const backend = createBackend()
    const store = createStatusStore({
      client: backend.client,
      visibility: createVisibility().visibility,
    })
    store.start()
    await settle()
    backend.opened[0]?.send(answer(true))
    await settle()

    backend.opened[0]?.end({ code: 'internal', message: 'broken' })
    await vi.advanceTimersByTimeAsync(5000)

    expect(store.change.value?.status.isReachable).toBe(true)
    expect(backend.opened).toHaveLength(2)
    store.stop()
  })

  it('closes the stream while the window is hidden and opens it again when it is shown', async () => {
    const backend = createBackend()
    const shown = createVisibility()
    const store = createStatusStore({ client: backend.client, visibility: shown.visibility })
    store.start()
    await settle()

    shown.set(false)
    await vi.advanceTimersByTimeAsync(60_000)
    expect(backend.signals[0]?.aborted).toBe(true)
    expect(backend.opened).toHaveLength(1)

    shown.set(true)
    await settle()
    expect(backend.opened).toHaveLength(2)
    store.stop()
  })

  it('opens a new stream at once on refresh, and none after it stops', async () => {
    const backend = createBackend()
    const store = createStatusStore({
      client: backend.client,
      visibility: createVisibility().visibility,
    })
    store.start()
    await settle()

    store.refresh()
    await settle()
    expect(backend.signals[0]?.aborted).toBe(true)
    expect(backend.opened).toHaveLength(2)

    store.stop()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(backend.signals[1]?.aborted).toBe(true)
    expect(backend.opened).toHaveLength(2)
  })
})

describe('createStatusStore after a refresh', () => {
  it('drops the late answer of the stream that the refresh closed', async () => {
    const late: { send: (change: StatusChange) => void }[] = []
    const watchStatus: StatusClient['watchStatus'] = async function* () {
      const answer = await new Promise<StatusChange>((resolve) => late.push({ send: resolve }))
      yield answer
      await new Promise<never>(() => undefined)
      return null
    }
    const store = createStatusStore({
      client: { watchStatus },
      visibility: createVisibility().visibility,
    })
    store.start()
    await settle()
    store.refresh()
    await settle()

    late[1]?.send(answer(true))
    await settle()
    late[0]?.send(answer(false))
    await settle()

    expect(store.change.value).toStrictEqual(answer(true))
  })
})
