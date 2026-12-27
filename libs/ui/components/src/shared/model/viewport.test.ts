/**
 * The size a component receives. jsdom performs no layout, so the observer and
 * the sizes are substituted.
 */
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, shallowRef, triggerRef } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Size } from '../lib/math/geometry'
import { hasWindow } from '../api/dom'
import type * as Dom from '../api/dom'
import { browserViewport } from '../api/viewport'
import { useFreeSpace, useViewport, useWholeViewport } from './viewport'

vi.mock('../api/dom', async (importOriginal) => {
  const dom = await importOriginal<typeof Dom>()
  return { ...dom, hasWindow: vi.fn(dom.hasWindow) }
})

afterEach(() => {
  vi.unstubAllGlobals()
})

/** One observer that was made, what it was given and whether it was released. */
interface Watcher {
  readonly tell: ResizeObserverCallback
  readonly observed: Element[]
  disconnected: boolean
}

const stubResizeObserver = (): Watcher[] => {
  const watchers: Watcher[] = []
  vi.stubGlobal(
    'ResizeObserver',
    class {
      private readonly watcher: Watcher
      constructor(tell: ResizeObserverCallback) {
        this.watcher = { tell, observed: [], disconnected: false }
        watchers.push(this.watcher)
      }
      observe(target: Element): void {
        this.watcher.observed.push(target)
      }
      disconnect(): void {
        this.watcher.disconnected = true
      }
    },
  )
  return watchers
}

const tellContent = (watcher: Watcher, width: number, height: number): void =>
  watcher.tell([{ contentRect: { width, height } } as ResizeObserverEntry], {} as ResizeObserver)

const tellBorder = (watcher: Watcher, inlineSize: number, blockSize: number): void =>
  watcher.tell(
    [{ borderBoxSize: [{ inlineSize, blockSize }] } as unknown as ResizeObserverEntry],
    {} as ResizeObserver,
  )

const createSizes = () => vi.fn<(size: Size) => void>()

const viewElement = (clientWidth: number, clientHeight: number): HTMLElement => {
  const element = document.createElement('div')
  Object.defineProperty(element, 'clientWidth', { value: clientWidth, configurable: true })
  Object.defineProperty(element, 'clientHeight', { value: clientHeight, configurable: true })
  return element
}

describe('an element watched for the size it takes', () => {
  it('receives every size it takes', () => {
    const watchers = stubResizeObserver()
    const took = createSizes()
    const element = viewElement(0, 0)

    browserViewport.watch(element, took)
    tellContent(watchers[0]!, 120, 80)
    tellContent(watchers[0]!, 30, 20)

    expect(watchers[0]!.observed).toStrictEqual([element])
    expect(took.mock.calls).toStrictEqual([
      [{ width: 120, height: 80 }],
      [{ width: 30, height: 20 }],
    ])
  })

  it('receives nothing of a box with no width or no height', () => {
    const watchers = stubResizeObserver()
    const took = createSizes()

    browserViewport.watch(viewElement(0, 0), took)
    tellContent(watchers[0]!, 0, 80)
    tellContent(watchers[0]!, 120, 0)
    tellContent(watchers[0]!, 0, 0)
    watchers[0]!.tell([], {} as ResizeObserver)

    expect(took).not.toHaveBeenCalled()
  })

  it('is release when the watching is stopped', () => {
    const watchers = stubResizeObserver()

    const stop = browserViewport.watch(viewElement(0, 0), createSizes())
    expect(watchers[0]!.disconnected).toBe(false)
    stop()

    expect(watchers[0]!.disconnected).toBe(true)
  })

  it('is watched by nothing where there is no observer', () => {
    vi.stubGlobal('ResizeObserver', undefined)

    const stop = browserViewport.watch(viewElement(0, 0), createSizes())

    expect(() => stop()).not.toThrow()
  })
})

describe('an element watched for the room it takes up whole', () => {
  it('receives the border box of every size it takes', () => {
    const watchers = stubResizeObserver()
    const took = createSizes()
    const element = viewElement(0, 0)

    browserViewport.watchWhole(element, took)
    tellBorder(watchers[0]!, 150, 90)

    expect(watchers[0]!.observed).toStrictEqual([element])
    expect(took).toHaveBeenCalledExactlyOnceWith({ width: 150, height: 90 })
  })

  it('receives what the element measures where the observer gives no border box', () => {
    const watchers = stubResizeObserver()
    const took = createSizes()
    const element = document.createElement('div')
    Object.defineProperty(element, 'offsetWidth', { value: 70 })
    Object.defineProperty(element, 'offsetHeight', { value: 40 })

    browserViewport.watchWhole(element, took)
    watchers[0]!.tell([{} as ResizeObserverEntry], {} as ResizeObserver)

    expect(took).toHaveBeenCalledExactlyOnceWith({ width: 70, height: 40 })
  })

  it('receives what the element measures where the observer reports nothing', () => {
    const watchers = stubResizeObserver()
    const took = createSizes()
    const element = document.createElement('div')
    Object.defineProperty(element, 'offsetWidth', { value: 70 })
    Object.defineProperty(element, 'offsetHeight', { value: 40 })

    browserViewport.watchWhole(element, took)
    watchers[0]!.tell([], {} as ResizeObserver)

    expect(took).toHaveBeenCalledExactlyOnceWith({ width: 70, height: 40 })
  })

  it('is release when the watching is stopped', () => {
    const watchers = stubResizeObserver()

    browserViewport.watchWhole(viewElement(0, 0), createSizes())()

    expect(watchers[0]!.disconnected).toBe(true)
  })

  it('is watched by nothing where there is no observer', () => {
    vi.stubGlobal('ResizeObserver', undefined)

    const stop = browserViewport.watchWhole(viewElement(0, 0), createSizes())

    expect(() => stop()).not.toThrow()
  })
})

describe('the room of the window', () => {
  it('is notified now, and again at every resize', () => {
    const took = createSizes()
    const stop = browserViewport.watchFreeSpace(took)

    expect(took).toHaveBeenCalledExactlyOnceWith({
      width: window.innerWidth,
      height: window.innerHeight,
    })

    vi.stubGlobal('innerWidth', 321)
    vi.stubGlobal('innerHeight', 123)
    window.dispatchEvent(new Event('resize'))
    expect(took).toHaveBeenLastCalledWith({ width: 321, height: 123 })
    expect(took).toHaveBeenCalledTimes(2)
    stop()
  })

  it('receives nothing once the watching is stopped', () => {
    const took = createSizes()
    browserViewport.watchFreeSpace(took)()
    took.mockClear()

    window.dispatchEvent(new Event('resize'))

    expect(took).not.toHaveBeenCalled()
  })

  it('is watched by nothing where there is no window', () => {
    vi.mocked(hasWindow).mockReturnValueOnce(false)

    const took = createSizes()
    const stop = browserViewport.watchFreeSpace(took)

    expect(took).not.toHaveBeenCalled()
    expect(() => stop()).not.toThrow()
  })
})

const mountViewport = (area: HTMLElement | null) => {
  const errors: unknown[] = []
  const target: { viewport?: ReturnType<typeof useViewport> } = {}
  const element = shallowRef(area)
  const wrapper = mount(
    defineComponent({
      setup() {
        target.viewport = useViewport(element)
        return () => h('div')
      },
    }),
    {
      global: {
        config: {
          errorHandler: (error: unknown) => {
            errors.push(error)
          },
        },
      },
    },
  )
  return { wrapper, errors, element, ...target.viewport! }
}

describe('the room of one element of a component', () => {
  it('is nothing before anything was measured', () => {
    const one = mountViewport(null)

    expect(one.viewport.value).toStrictEqual({ width: 0, height: 0 })
    one.wrapper.unmount()
  })

  it('is measured where the element remains when the component is drawn', () => {
    stubResizeObserver()
    const one = mountViewport(viewElement(200, 100))

    expect(one.viewport.value).toStrictEqual({ width: 200, height: 100 })
    one.wrapper.unmount()
  })

  it('is measured again whenever it is requested to', () => {
    stubResizeObserver()
    const one = mountViewport(null)

    one.measure()
    expect(one.viewport.value).toStrictEqual({ width: 0, height: 0 })

    one.element.value = viewElement(50, 60)
    one.measure()
    expect(one.viewport.value).toStrictEqual({ width: 50, height: 60 })
    one.wrapper.unmount()
  })

  it('is not a measurement where the element has no width or no height', () => {
    stubResizeObserver()
    const zeroWidth = mountViewport(viewElement(0, 100))
    const tall = mountViewport(viewElement(200, 0))

    expect(zeroWidth.viewport.value).toStrictEqual({ width: 0, height: 0 })
    expect(tall.viewport.value).toStrictEqual({ width: 0, height: 0 })
    zeroWidth.wrapper.unmount()
    tall.wrapper.unmount()
  })

  it('takes every size the element takes after it was drawn', () => {
    const watchers = stubResizeObserver()
    const element = viewElement(200, 100)
    const one = mountViewport(element)

    expect(watchers).toHaveLength(1)
    expect(watchers[0]!.observed).toStrictEqual([element])
    tellContent(watchers[0]!, 320, 240)

    expect(one.viewport.value).toStrictEqual({ width: 320, height: 240 })
    one.wrapper.unmount()
  })

  it('watches nothing where there is no element', () => {
    const watchers = stubResizeObserver()
    const one = mountViewport(null)

    expect(watchers).toHaveLength(0)
    one.wrapper.unmount()
    expect(one.errors).toStrictEqual([])
  })

  it('stops watching when the component is unmounted', () => {
    const watchers = stubResizeObserver()
    const one = mountViewport(viewElement(200, 100))

    one.wrapper.unmount()

    expect(watchers[0]!.disconnected).toBe(true)
  })

  it('goes without a fault where it never watched anything', () => {
    stubResizeObserver()
    const one = mountViewport(null)

    one.wrapper.unmount()

    expect(one.errors).toStrictEqual([])
  })
})

describe('an element that is replaced', () => {
  it('is release, and the one that takes its place is watched', async () => {
    const watchers = stubResizeObserver()
    const first = viewElement(200, 100)
    const second = viewElement(300, 150)
    const one = mountViewport(first)

    one.element.value = second
    await nextTick()

    expect(watchers).toHaveLength(2)
    expect(watchers[0]!.disconnected).toBe(true)
    expect(watchers[1]!.observed).toStrictEqual([second])
    expect(one.viewport.value).toStrictEqual({ width: 300, height: 150 })
    one.wrapper.unmount()
  })

  it('is watched once however it evaluates to stand', async () => {
    const watchers = stubResizeObserver()
    const one = mountViewport(null)
    const element = viewElement(200, 100)

    one.element.value = element
    await nextTick()
    triggerRef(one.element)
    await nextTick()

    expect(watchers).toHaveLength(1)
    expect(watchers[0]!.disconnected).toBe(false)

    one.element.value = null
    await nextTick()
    expect(watchers).toHaveLength(1)
    expect(watchers[0]!.disconnected).toBe(true)
    one.wrapper.unmount()
  })
})

describe('the whole room of one element of a component', () => {
  it('is every border box the element takes, and is release with the component', () => {
    const watchers = stubResizeObserver()
    const target: { viewport?: ReturnType<typeof useWholeViewport> } = {}
    const element = shallowRef<HTMLElement | null>(viewElement(0, 0))
    const wrapper = mount(
      defineComponent({
        setup() {
          target.viewport = useWholeViewport(element)
          return () => h('div')
        },
      }),
    )

    expect(target.viewport!.viewport.value).toStrictEqual({ width: 0, height: 0 })
    tellBorder(watchers[0]!, 90, 40)
    expect(target.viewport!.viewport.value).toStrictEqual({ width: 90, height: 40 })

    wrapper.unmount()
    expect(watchers[0]!.disconnected).toBe(true)
  })
})

describe('the room of the window, retained by a component', () => {
  const mountFreeSpace = (
    port: Parameters<typeof useFreeSpace>[0],
    onChange?: (size: Size) => void,
  ) => {
    const target: { room?: ReturnType<typeof useFreeSpace> } = {}
    const wrapper = mount(
      defineComponent({
        setup() {
          target.room = useFreeSpace(port, onChange)
          return () => h('div')
        },
      }),
    )
    return { wrapper, ...target.room! }
  }

  it('starts at zero before the port reports a size', () => {
    const stop = vi.fn()
    const one = mountFreeSpace({ ...browserViewport, watchFreeSpace: () => stop })
    expect(one.room.value).toStrictEqual({ width: 0, height: 0 })
    one.wrapper.unmount()
    expect(stop).toHaveBeenCalledTimes(1)
  })

  it('is measured when the component is drawn, and at every resize', () => {
    const onChange = createSizes()
    const one = mountFreeSpace(undefined, onChange)

    expect(one.room.value).toStrictEqual({ width: window.innerWidth, height: window.innerHeight })
    expect(onChange).toHaveBeenCalledTimes(1)

    vi.stubGlobal('innerWidth', 411)
    vi.stubGlobal('innerHeight', 222)
    window.dispatchEvent(new Event('resize'))
    expect(one.room.value).toStrictEqual({ width: 411, height: 222 })
    expect(onChange).toHaveBeenCalledTimes(2)
    one.wrapper.unmount()
  })

  it('is watched through the port it is given, and release with the component', () => {
    const stop = vi.fn()
    const watchFreeSpace = vi.fn<(took: (size: Size) => void) => () => void>((took) => {
      took({ width: 5, height: 6 })
      return stop
    })
    const one = mountFreeSpace({ ...browserViewport, watchFreeSpace })

    expect(one.room.value).toStrictEqual({ width: 5, height: 6 })
    one.wrapper.unmount()
    expect(stop).toHaveBeenCalledTimes(1)
  })
})
