import { effectScope, nextTick, shallowRef } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useScrollEdges } from './useScrollEdges'

const getEdges = (scrollTop: number, scrollHeight = 300) => {
  const area = document.createElement('div')
  Object.defineProperties(area, {
    scrollTop: { value: scrollTop },
    clientHeight: { value: 100 },
    scrollHeight: { value: scrollHeight },
  })
  const scope = effectScope()
  const { edges } = scope.run(() => useScrollEdges(shallowRef(area)))!
  scope.stop()
  return edges
}

describe('the edges of a scrolled area', () => {
  it('hide content below at the top, on both sides in the middle, and above at the end', () => {
    expect(getEdges(0)).toEqual({ hasEarlier: false, hasLater: true })
    expect(getEdges(80)).toEqual({ hasEarlier: true, hasLater: true })
    expect(getEdges(199)).toEqual({ hasEarlier: true, hasLater: false })
    expect(getEdges(200)).toEqual({ hasEarlier: true, hasLater: false })
  })

  afterEach(() => vi.unstubAllGlobals())

  it('start clear and follow the area and its content through replacement and resizing', async () => {
    const observe = vi.fn()
    const disconnect = vi.fn()
    const observer = { resize: vi.fn<() => void>() }
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(report: () => void) {
          observer.resize = vi.fn(report)
        }
        observe = observe
        disconnect = disconnect
      },
    )
    const area = shallowRef<HTMLElement | null>(null)
    const content = shallowRef<HTMLElement | null>(null)
    const scope = effectScope()
    const { edges } = scope.run(() => useScrollEdges(area, content))!
    expect(edges).toStrictEqual({ hasEarlier: false, hasLater: false })
    observe.mockClear()
    area.value = document.createElement('div')
    Object.defineProperty(area.value, 'scrollHeight', { value: 300 })
    expect(observe).not.toHaveBeenCalled()
    await nextTick()
    expect(edges.hasLater).toBe(true)
    expect(observe).toHaveBeenCalledWith(area.value)
    content.value = document.createElement('p')
    await nextTick()
    expect(observe).toHaveBeenCalledWith(content.value)
    area.value.scrollTop = 200
    observer.resize()
    expect(edges.hasEarlier).toBe(true)
    disconnect.mockClear()
    scope.stop()
    expect(disconnect).toHaveBeenCalledOnce()
  })

  it('hide nothing when all the content fits', () => {
    expect(getEdges(0, 100)).toEqual({ hasEarlier: false, hasLater: false })
  })
})
