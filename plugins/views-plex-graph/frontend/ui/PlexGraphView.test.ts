import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { asValue } from '@numen/plugin-sdk'
import PlexGraphView from './PlexGraphView.vue'
import PlexLinkInspectorPopover from './PlexLinkInspectorPopover.vue'
import PlexQuickLinkPopover from './PlexQuickLinkPopover.vue'
import { createLine, settle, viewOn, type RelatedNoteInput } from '../fixtures'
import { createHost } from '../fixtures/host'
import { NODE_MENU, readLookOf } from '../fixtures/plexTab'
import { createPlexKind } from '../model/kind'
import { LONG_PRESS_DELAY } from '../plex/model/interaction/longPress'
import { t } from '../lib/t'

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

let resize: (width: number, height: number) => void

beforeEach(() => {
  Object.defineProperty(navigator, 'maxTouchPoints', { configurable: true, value: 5 })
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private readonly took: ResizeObserverCallback) {}
      observe(target: Element) {
        if (!target.classList.contains('plex-frame')) return
        resize = (width, height) => {
          const contentRect = { width, height } as DOMRectReadOnly
          this.took([{ contentRect } as ResizeObserverEntry], this as unknown as ResizeObserver)
        }
        resize(1200, 800)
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

    expect(tab.find(`[role="dialog"][aria-label="${t('quickLink.name')}"]`).exists()).toBe(true)
    expect(tab.getComponent(PlexQuickLinkPopover).props('at')).toStrictEqual({ x: 640, y: 40 })
    expect(state.menu.request.value).toBeNull()
  })
})

describe('a quick link from a related note', () => {
  async function openQuickLink() {
    const { host } = createHost({ opening: 'Ontology.md' })
    const { kind } = createPlexKind(
      { ...host, look: readLookOf({ animationLength: 0 }) },
      () => viewOn('Ontology.md', ['Axiom.md']).view,
      PlexGraphView,
    )
    const state = kind.open!('Ontology.md', 'plex:1')
    const tab = mount(PlexGraphView, { props: { state }, attachTo: document.body })
    await settle()
    const from = state.canvas.picture.value!.nodes.find((node) => node.title === 'Axiom')!.id
    state.quickLink.openQuickLink({ from, relation: 'child', at: { x: 10, y: 10 } })
    await settle()
    const input = tab.getComponent(PlexQuickLinkPopover).get('input')
    await input.setValue('A new theorem')
    return { tab, state, input }
  }

  it('keeps the typed title when a new note appears and closes when the source disappears', async () => {
    const { tab, state } = await openQuickLink()
    const { view } = state.canvas
    view.noteGraph.value = viewOn('Ontology.md', ['Axiom.md', 'Category.md']).view.noteGraph.value
    await settle()
    expect(tab.getComponent(PlexQuickLinkPopover).get('input').element.value).toBe('A new theorem')

    view.noteGraph.value = viewOn('Ontology.md', ['Category.md']).view.noteGraph.value
    await settle()
    expect(tab.findComponent(PlexQuickLinkPopover).exists()).toBe(false)
    tab.unmount()
  })

  it('closes on a focus change even when the source is still visible', async () => {
    const { tab, state } = await openQuickLink()
    const { view } = state.canvas
    view.here.value = 'Category.md'
    view.noteGraph.value = viewOn('Category.md', ['Axiom.md']).view.noteGraph.value
    await settle()
    expect(tab.findComponent(PlexQuickLinkPopover).exists()).toBe(false)
    tab.unmount()
  })

  it('keeps the title on resize until the source no longer fits', async () => {
    const { tab, state } = await openQuickLink()
    resize(1400, 900)
    await settle()
    expect(tab.getComponent(PlexQuickLinkPopover).get('input').element.value).toBe('A new theorem')

    resize(160, 100)
    await settle()
    expect(state.canvas.picture.value!.nodes).toHaveLength(2)
    expect(tab.find('.plex-frame__overflow').exists()).toBe(true)
    expect(tab.findComponent(PlexQuickLinkPopover).exists()).toBe(false)
    tab.unmount()
  })

  it('closes when the graph disappears', async () => {
    const { tab, state } = await openQuickLink()
    state.canvas.view.noteGraph.value = null
    await settle()
    expect(tab.findComponent(PlexQuickLinkPopover).exists()).toBe(false)
    tab.unmount()
  })

  it('closes when Escape is pressed in the title field', async () => {
    const { tab, input } = await openQuickLink()
    await input.trigger('keydown', { key: 'Escape' })
    await settle()
    expect(tab.findComponent(PlexQuickLinkPopover).exists()).toBe(false)
    tab.unmount()
  })
})

describe('the link inspector over a picture that changes', () => {
  it('stays open while its connection is drawn as it was opened, and closes once it is not', async () => {
    const { host } = createHost({ opening: 'Ontology.md' })
    const getNoteConnection = async () => asValue(createLine('Ontology.md', { path: 'Axiom.md' }))
    const { kind } = createPlexKind(
      {
        ...host,
        slots: { ...host.slots!, getEntries: () => NODE_MENU },
        relations: { ...host.relations, getNoteConnection },
      },
      () => viewOn('Ontology.md', ['Axiom.md']).view,
      PlexGraphView,
    )
    const state = kind.open!('Ontology.md', 'plex:1')
    const tab = mount(PlexGraphView, { props: { state }, attachTo: document.body })
    await settle()
    const show = async (...related: RelatedNoteInput[]) => {
      state.canvas.view.noteGraph.value = viewOn('Ontology.md', related).view.noteGraph.value
      await settle()
    }
    const [line] = state.canvas.picture.value!.edges
    await state.inspector.openLinkInspector(`${line!.from} ${line!.to}`, { x: 10, y: 10 })
    await settle()
    state.menu.openMenu({ node: line!.from, at: { x: 12, y: 14 }, opening: 'pointer' })
    expect(state.menu.request.value).not.toBeNull()

    await show('Axiom.md', 'Category.md')
    expect(state.menu.request.value).toBeNull()
    expect(tab.findComponent(PlexLinkInspectorPopover).exists()).toBe(true)

    await show({ path: 'Axiom.md', label: 'follows from' }, 'Category.md')
    expect(tab.findComponent(PlexLinkInspectorPopover).exists()).toBe(false)
  })
})
