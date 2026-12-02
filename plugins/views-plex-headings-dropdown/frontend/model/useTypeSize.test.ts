import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { DESIGNED_TYPE } from '../lib/measures'
import { useTypeSize } from './useTypeSize'

interface FakeResizeEntry {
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
  document.body.replaceChildren()
})

describe('useTypeSize', () => {
  it('returns the designed size without appending a probe when ResizeObserver is unavailable', () => {
    vi.stubGlobal('ResizeObserver', undefined)

    const type = useTypeSize()

    expect(type.value).toBe(DESIGNED_TYPE)
    expect(document.body.children).toHaveLength(0)
  })

  it('measures a hidden probe element and removes it when the scope disposes', () => {
    const fake = createFakeResizeObserver()
    vi.stubGlobal('ResizeObserver', fake.FakeResizeObserver)
    const scope = effectScope()

    const type = scope.run(() => useTypeSize())!

    expect(type.value).toBe(DESIGNED_TYPE)
    expect(fake.observed).toHaveLength(1)
    const probe = fake.observed[0]!
    expect(probe.getAttribute('aria-hidden')).toBe('true')
    expect(document.body.contains(probe)).toBe(true)

    fake.trigger([{ contentRect: { width: 16 } }])
    expect(type.value).toBe(16)

    fake.trigger([{ contentRect: { width: 0 } }])
    expect(type.value).toBe(16)

    fake.trigger([])
    expect(type.value).toBe(16)

    scope.stop()
    expect(fake.getDisconnectCount()).toBe(1)
    expect(document.body.contains(probe)).toBe(false)
  })
})
