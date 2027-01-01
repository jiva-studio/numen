import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { TITLE_MIN_WIDTH } from '../lib/layout'
import { buildCommand, view } from '../testing/entries'
import { getFitKey, useBarFit, type BarRow } from './useBarFit'

interface FakeResizeEntry {
  readonly target: Element
  readonly contentRect: { readonly width: number; readonly height: number }
  readonly borderBoxSize: readonly { readonly inlineSize: number; readonly blockSize: number }[]
}

interface ObserverRecord {
  readonly callback: (entries: readonly FakeResizeEntry[]) => void
  readonly observed: Element[]
  disconnectCount: number
}

function createFakeResizeObserver() {
  const records: ObserverRecord[] = []

  class FakeResizeObserver {
    private readonly record: ObserverRecord
    constructor(callback: (entries: readonly FakeResizeEntry[]) => void) {
      this.record = { callback, observed: [], disconnectCount: 0 }
      records.push(this.record)
    }
    observe(target: Element) {
      this.record.observed.push(target)
    }
    unobserve() {
      return undefined
    }
    disconnect() {
      this.record.disconnectCount += 1
    }
  }

  return {
    FakeResizeObserver,
    records,
    triggerFor(target: Element, width: number) {
      for (const record of records) {
        if (record.observed.includes(target)) {
          record.callback([
            {
              target,
              contentRect: { width, height: 36 },
              borderBoxSize: [{ inlineSize: width, blockSize: 36 }],
            },
          ])
        }
      }
    },
  }
}

function setOffsetWidth(el: HTMLElement, width: number): void {
  Object.defineProperty(el, 'offsetWidth', { value: width, configurable: true })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useBarFit', () => {
  it('mounts and unmounts cleanly when ResizeObserver is unavailable or start ref is null', () => {
    vi.stubGlobal('ResizeObserver', undefined)
    const Host = defineComponent({
      setup() {
        const start = ref<HTMLElement | null>(null)
        const { fit } = useBarFit(
          start,
          () => [{ prefix: 'c', entries: [buildCommand('a')] }],
          () => 0,
        )
        return { fit }
      },
      render() {
        return h('div')
      },
    })

    const wrapper = mount(Host)
    expect(wrapper.vm.fit.overflow).toStrictEqual([])
    wrapper.unmount()
  })

  it('measures entry widths, uses command width as menu fallback, prefers moreWidth, updates on resize, and disconnects on unmount', async () => {
    const fake = createFakeResizeObserver()
    vi.stubGlobal('ResizeObserver', fake.FakeResizeObserver)

    const v1 = view('v1')
    const c0 = buildCommand('c0')
    const c1 = buildCommand('c1')
    const c2 = buildCommand('c2')
    const rows = ref<readonly BarRow[]>([{ prefix: 'bar', entries: [v1, c0, c1, c2] }])
    const showMore = ref(false)
    const tick = ref(0)

    const Host = defineComponent({
      setup() {
        const start = ref<HTMLElement | null>(null)
        const { fit } = useBarFit(
          start,
          () => rows.value,
          () => TITLE_MIN_WIDTH,
        )
        return { start, fit, rows, showMore, tick }
      },
      render() {
        return h(
          'div',
          { ref: 'start', 'data-tick': String(this.tick) },
          [
            ...this.rows[0]!.entries.map((entry) =>
              h('div', { 'data-title-bar-entry': getFitKey('bar', entry) }),
            ),
            this.showMore ? h('button', { 'data-title-bar-more': '' }) : null,
          ].filter((node) => node !== null),
        )
      },
    })

    const wrapper = mount(Host)
    const area = wrapper.element as HTMLElement
    const entryEls = Array.from(area.querySelectorAll<HTMLElement>('[data-title-bar-entry]'))

    // v1 = 60 (view), c0 = 0 (unmeasured command), c1 = 30, c2 = 30 -> total = 120, fallback buttonWidth = 30
    setOffsetWidth(entryEls[0]!, 60)
    setOffsetWidth(entryEls[1]!, 0)
    setOffsetWidth(entryEls[2]!, 30)
    setOffsetWidth(entryEls[3]!, 30)

    // Trigger onUpdated(measure) so offsetWidths are read
    tick.value += 1
    await nextTick()

    // Set viewport room = 119 (v1=60 + c1=30 + c2=30 = 120 > 119; dropping c2 leaves 90 + buttonWidth(30) = 120 > 119; dropping c1 too leaves 60 + 30 = 90 <= 119)
    fake.triggerFor(area, TITLE_MIN_WIDTH + 119)
    await nextTick()
    expect(wrapper.vm.fit.overflow).toStrictEqual([getFitKey('bar', c1), getFitKey('bar', c2)])

    // Now render the more button with width 50 -> moreWidth(50) overrides buttonWidth(30).
    // With room = 100: v1(60) + more(50) = 110 > 100 so even v1 must be hidden once all commands overflow!
    showMore.value = true
    await nextTick()
    const moreEl = area.querySelector<HTMLElement>('[data-title-bar-more]')!
    setOffsetWidth(moreEl, 50)
    tick.value += 1
    await nextTick()

    fake.triggerFor(area, TITLE_MIN_WIDTH + 100)
    await nextTick()
    expect(wrapper.vm.fit.hidden.has(getFitKey('bar', v1))).toBe(true)

    // Resize an entry via ResizeObserver callback (c1 grows from 30 to 40 -> total changes)
    setOffsetWidth(entryEls[2]!, 40)
    fake.triggerFor(entryEls[2]!, 40)
    await nextTick()

    // With room = 160 and moreWidth = 50: v1(60) + c1(40) + c2(30) = 130 <= 160 (all fit!)
    fake.triggerFor(area, TITLE_MIN_WIDTH + 160)
    await nextTick()
    expect(wrapper.vm.fit.overflow).toStrictEqual([])

    const barObserver = fake.records.find((r) => r.observed.includes(entryEls[0]!))!
    expect(barObserver.disconnectCount).toBe(0)
    wrapper.unmount()
    expect(barObserver.disconnectCount).toBe(1)
  })
})
