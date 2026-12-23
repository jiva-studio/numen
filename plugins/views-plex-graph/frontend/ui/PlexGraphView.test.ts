import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import PlexGraphView from './PlexGraphView.vue'
import PlexQuickLinkPopover from './PlexQuickLinkPopover.vue'
import { settle, viewOn } from '../fixtures'
import { createHost } from '../fixtures/host'
import { createPlexKind } from '../model/kind'
import { LONG_PRESS_DELAY } from '../plex/model/interaction/longPress'
import { WORDS as words } from '../words'

/** One plex unit to the pixel, with the focus in the middle of 1200 by 800. */
function stubDrawing(svg: SVGSVGElement) {
  const inverse = { a: 1, b: 0, c: 0, d: 1, e: -600, f: -400 }
  Object.defineProperty(svg, 'getScreenCTM', { value: () => ({ inverse: () => inverse }) })
  svg.setPointerCapture = vi.fn()
  svg.releasePointerCapture = vi.fn()
}

const touch = (type: string, x: number, y: number) =>
  new PointerEvent(type, {
    clientX: x,
    clientY: y,
    pointerId: 1,
    pointerType: 'touch',
    bubbles: true,
    cancelable: true,
  })

beforeEach(() => {
  Object.defineProperty(navigator, 'maxTouchPoints', { configurable: true, value: 5 })
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private readonly took: ResizeObserverCallback) {}
      observe(target: Element) {
        if (!target.classList.contains('plex-frame')) return
        const contentRect = { width: 1200, height: 800 } as DOMRectReadOnly
        this.took([{ contentRect } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }
      disconnect = () => undefined
    },
  )
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  Reflect.deleteProperty(navigator, 'maxTouchPoints')
  document.body.replaceChildren()
})

describe('a line drawn by a finger on the phone', () => {
  const mountTab = async () => {
    const { host } = createHost({ opening: 'Ontology.md' })
    const { kind } = createPlexKind(host, () => viewOn('Ontology.md').view, PlexGraphView)
    const state = kind.open!('Ontology.md', 'plex:1')
    const tab = mount(PlexGraphView, { props: { state }, attachTo: document.body })
    await settle()
    const svg = tab.get('svg.plex').element as SVGSVGElement
    stubDrawing(svg)
    return { tab, state, svg, node: tab.get('[aria-label^="Ontology"]').element }
  }

  it('opens the title field at the point of release after a long hold', async () => {
    const { tab, state, svg, node } = await mountTab()
    vi.useFakeTimers()

    node.dispatchEvent(touch('pointerdown', 600, 400))
    vi.advanceTimersByTime(LONG_PRESS_DELAY)
    await nextTick()
    expect(tab.find('.plex__thread').exists()).toBe(true)
    vi.advanceTimersByTime(100)
    node.dispatchEvent(touch('contextmenu', 600, 400))
    vi.advanceTimersByTime(500)
    svg.dispatchEvent(touch('pointermove', 640, 40))
    svg.dispatchEvent(touch('pointerup', 640, 40))
    await nextTick()

    expect(tab.find(`[role="dialog"][aria-label="${words.newThought}"]`).exists()).toBe(true)
    expect(tab.getComponent(PlexQuickLinkPopover).props('at')).toStrictEqual({ x: 640, y: 40 })
    expect(state.menu.request.value).toBeNull()
  })
})
