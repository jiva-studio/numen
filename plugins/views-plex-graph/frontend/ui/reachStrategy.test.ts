/**
 * Reaching out from a node by resting on it, for a reader with no hover.
 *
 * The same plumbing as the handle, reached another way: what is checked here is
 * that a rest starts a gesture and that the handle is gone while it is the
 * strategy, not the arithmetic of where the gesture lands.
 */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import Plex from './Plex.vue'
import { byHandle, createLongPressStrategy } from '../plex/model/interaction/reachStrategy'
import { byDoubleClick, createDoubleTapStrategy } from '../plex/model/interaction/destination'
import { APART, TAP } from '../plex/model/interaction/touchTiming'
import { LONG_PRESS_DELAY } from '../plex/model/interaction/longPress'
import { build } from '../lib/layout/fixtures/build'
import { fixedViewport } from '../lib/layout/fixtures/viewport'

const GRAPH = build('A node', { parent: 1, child: 2, jump: 1 })

function stubMatrix(element: SVGSVGElement) {
  const screen = {
    a: 1,
    b: 0,
    c: 0,
    d: 1,
    e: 600,
    f: 400,
    inverse: () => ({ a: 1, b: 0, c: 0, d: 1, e: -600, f: -400 }),
  }
  Object.defineProperty(element, 'getScreenCTM', { value: () => screen, configurable: true })
  element.setPointerCapture = vi.fn()
  element.releasePointerCapture = vi.fn()
}

const mountPlex = async (props: Partial<InstanceType<typeof Plex>['$props']> = {}) => {
  const plex = mount(Plex, {
    props: {
      graph: GRAPH,
      viewport: fixedViewport,
      ...props,
      look: { duration: 0 },
      behavior: { reaching: createLongPressStrategy(), ...props.behavior },
    },
    attachTo: document.body,
  })
  await nextTick()
  const svg = plex.find('svg').element as SVGSVGElement
  stubMatrix(svg)
  return { plex, svg }
}

const pointer = (type: string, x: number, y: number, overrides: PointerEventInit = {}) =>
  new PointerEvent(type, { clientX: x, clientY: y, pointerId: 1, bubbles: true, ...overrides })

afterEach(() => {
  vi.useRealTimers()
})

describe('resting on a node', () => {
  it('offers no handle, because there is no hover to find one with', async () => {
    const { plex } = await mountPlex()
    await plex.get('[aria-label^="A node"]').trigger('pointerenter')
    expect(plex.find('.plex__handle').exists()).toBe(false)
  })

  it('leaves the handle where the hand is the reader', async () => {
    const { plex } = await mountPlex({ behavior: { reaching: byHandle } })
    await plex.get('[aria-label^="A node"]').trigger('pointerenter')
    expect(plex.find('.plex__handle').exists()).toBe(true)
  })

  it('reaches out into the relation the finger then travels to', async () => {
    vi.useFakeTimers()
    const { plex, svg } = await mountPlex()

    plex
      .get('[aria-label^="A node"]')
      .element.dispatchEvent(pointer('pointerdown', 600, 400, { pointerType: 'touch' }))
    vi.advanceTimersByTime(LONG_PRESS_DELAY)
    await plex.vm.$nextTick()

    svg.dispatchEvent(pointer('pointermove', 600, 40))
    svg.dispatchEvent(pointer('pointerup', 600, 40))
    await plex.vm.$nextTick()

    expect(plex.emitted('create')).toStrictEqual([['focus', 'parent']])
  })

  it('leaves a tap alone, so a node still travels when touched', async () => {
    vi.useFakeTimers()
    const { plex } = await mountPlex()
    const node = plex.get('[aria-label^="A node"]')

    node.element.dispatchEvent(pointer('pointerdown', 600, 400, { pointerType: 'touch' }))
    node.element.dispatchEvent(pointer('pointerup', 600, 400, { pointerType: 'touch' }))
    vi.advanceTimersByTime(LONG_PRESS_DELAY)
    await plex.vm.$nextTick()

    expect(plex.emitted('create')).toBeUndefined()
  })
})

describe('the context menu Android sends for a long press', () => {
  const touch = (type: string, x: number, y: number) =>
    pointer(type, x, y, { pointerType: 'touch', cancelable: true })

  const pressNode = async (props: Partial<InstanceType<typeof Plex>['$props']> = {}) => {
    vi.useFakeTimers()
    const { plex, svg } = await mountPlex(props)
    const node = plex.get('[aria-label^="A node"]').element
    node.dispatchEvent(touch('pointerdown', 600, 400))
    return { plex, svg, node }
  }

  /** Chromium sends the event to the node under the finger, although the drawing has captured the pointer. */
  const holdUntilContextMenu = async () => {
    const held = await pressNode()
    vi.advanceTimersByTime(LONG_PRESS_DELAY)
    await nextTick()
    expect(held.plex.find('.plex__thread').exists()).toBe(true)

    vi.advanceTimersByTime(100)
    const contextMenu = touch('contextmenu', 600, 400)
    held.node.dispatchEvent(contextMenu)
    await nextTick()
    return { ...held, contextMenu }
  }

  it('leaves the line under the finger', async () => {
    const { plex } = await holdUntilContextMenu()
    expect(plex.find('.plex__thread').exists()).toBe(true)
  })

  it('opens neither the menu of the node nor the menu of the browser during a line', async () => {
    const { plex, contextMenu } = await holdUntilContextMenu()
    expect(contextMenu.defaultPrevented).toBe(true)
    expect(plex.emitted('menu')).toBeUndefined()
  })

  it('lets the drag that follows create a note', async () => {
    const { plex, svg } = await holdUntilContextMenu()

    svg.dispatchEvent(touch('pointermove', 600, 40))
    svg.dispatchEvent(touch('pointerup', 600, 40))
    await nextTick()

    expect(plex.emitted('create')).toStrictEqual([['focus', 'parent']])
    expect(plex.find('.plex__thread').exists()).toBe(false)
  })

  it('asks for the menu of the node when no line can be drawn', async () => {
    const { plex, node } = await pressNode({ drag: { creatable: [] } })
    vi.advanceTimersByTime(LONG_PRESS_DELAY + 100)
    const contextMenu = touch('contextmenu', 600, 400)

    node.dispatchEvent(contextMenu)
    await nextTick()

    expect(plex.find('.plex__thread').exists()).toBe(false)
    expect(plex.emitted('menu')).toStrictEqual([['focus', { x: 600, y: 400 }, 'pointer']])
    expect(contextMenu.defaultPrevented).toBe(true)
  })
})

describe('asking for a node on its own', () => {
  it('answers the second click where the hand is the reader', async () => {
    const { plex } = await mountPlex({ behavior: { showing: byDoubleClick } })
    await plex.get('[aria-label^="A node"]').trigger('dblclick')
    expect(plex.emitted('show')).toStrictEqual([['focus', 'current']])
  })

  it('answers two taps where the finger is', async () => {
    vi.useFakeTimers()
    const { plex } = await mountPlex({ behavior: { showing: createDoubleTapStrategy() } })
    const node = plex.get('[aria-label^="A node"]')

    node.element.dispatchEvent(pointer('pointerup', 600, 400, { pointerType: 'touch' }))
    node.element.dispatchEvent(pointer('pointerup', 600, 400, { pointerType: 'touch' }))
    await plex.vm.$nextTick()

    expect(plex.emitted('show')).toStrictEqual([['focus', 'current']])
  })

  it('leaves two taps too far apart in time alone', async () => {
    vi.useFakeTimers()
    const { plex } = await mountPlex({ behavior: { showing: createDoubleTapStrategy() } })
    const node = plex.get('[aria-label^="A node"]')

    node.element.dispatchEvent(pointer('pointerup', 600, 400, { pointerType: 'touch' }))
    vi.advanceTimersByTime(TAP + 1)
    node.element.dispatchEvent(pointer('pointerup', 600, 400, { pointerType: 'touch' }))
    await plex.vm.$nextTick()

    expect(plex.emitted('show')).toBeUndefined()
  })

  it('leaves two taps too far apart on the screen alone', async () => {
    vi.useFakeTimers()
    const { plex } = await mountPlex({ behavior: { showing: createDoubleTapStrategy() } })
    const node = plex.get('[aria-label^="A node"]')

    node.element.dispatchEvent(pointer('pointerup', 600, 400, { pointerType: 'touch' }))
    node.element.dispatchEvent(pointer('pointerup', 600 + APART + 1, 400, { pointerType: 'touch' }))
    await plex.vm.$nextTick()

    expect(plex.emitted('show')).toBeUndefined()
  })

  it('takes no second click while the finger is the reader', async () => {
    const { plex } = await mountPlex({ behavior: { showing: createDoubleTapStrategy() } })
    await plex.get('[aria-label^="A node"]').trigger('dblclick')
    expect(plex.emitted('show')).toBeUndefined()
  })
})
