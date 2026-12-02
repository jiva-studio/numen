import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { useElementWidth } from './useElementWidth'

interface FakeResizeEntry {
  readonly borderBoxSize: readonly { readonly inlineSize: number }[]
  readonly contentRect: { readonly width: number }
}

type FakeResizeCallback = (entries: readonly FakeResizeEntry[]) => void

function createFakeResizeObserver() {
  let callback: FakeResizeCallback | null = null
  const observed: Element[] = []
  let disconnectCount = 0

  class FakeResizeObserver {
    constructor(cb: FakeResizeCallback) {
      callback = cb
    }
    observe(target: Element) {
      observed.push(target)
    }
    unobserve() {
      return undefined
    }
    disconnect() {
      disconnectCount += 1
    }
  }

  return {
    FakeResizeObserver,
    observed,
    getDisconnectCount: () => disconnectCount,
    trigger: (entries: readonly FakeResizeEntry[]) => callback?.(entries),
  }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useElementWidth', () => {
  it('returns zero when ResizeObserver is unavailable', () => {
    vi.stubGlobal('ResizeObserver', undefined)
    const element = ref<HTMLElement | null>(document.createElement('div'))

    const width = useElementWidth(element)

    expect(width.value).toBe(0)
  })

  it('tracks borderBoxSize and falls back to contentRect width', async () => {
    const fake = createFakeResizeObserver()
    vi.stubGlobal('ResizeObserver', fake.FakeResizeObserver)
    const scope = effectScope()
    const el = document.createElement('div')
    const element = ref<HTMLElement | null>(el)

    const width = scope.run(() => useElementWidth(element))!
    await nextTick()

    expect(fake.observed).toStrictEqual([el])

    fake.trigger([{ borderBoxSize: [{ inlineSize: 240 }], contentRect: { width: 200 } }])
    expect(width.value).toBe(240)

    fake.trigger([{ borderBoxSize: [], contentRect: { width: 185 } }])
    expect(width.value).toBe(185)

    fake.trigger([])
    expect(width.value).toBe(185)

    scope.stop()
  })

  it('resets width and re-observes when element changes, and disconnects on dispose', async () => {
    const fake = createFakeResizeObserver()
    vi.stubGlobal('ResizeObserver', fake.FakeResizeObserver)
    const scope = effectScope()
    const first = document.createElement('div')
    const second = document.createElement('div')
    const element = ref<HTMLElement | null>(first)

    const width = scope.run(() => useElementWidth(element))!
    await nextTick()
    fake.trigger([{ borderBoxSize: [{ inlineSize: 160 }], contentRect: { width: 160 } }])
    expect(width.value).toBe(160)

    const disconnectsBeforeNull = fake.getDisconnectCount()
    element.value = null
    await nextTick()
    expect(width.value).toBe(0)
    expect(fake.getDisconnectCount()).toBeGreaterThan(disconnectsBeforeNull)

    element.value = second
    await nextTick()
    expect(fake.observed).toStrictEqual([first, second])

    const disconnectsBeforeDispose = fake.getDisconnectCount()
    scope.stop()
    expect(fake.getDisconnectCount()).toBe(disconnectsBeforeDispose + 1)
  })
})
