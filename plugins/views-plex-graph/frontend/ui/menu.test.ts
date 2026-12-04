/**
 * Opening a menu from a node.
 *
 * The plex reports which node the menu was requested on, where, and from what.
 * The menu contents and the effect of choosing an item are outside this module.
 */
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import Plex from './Plex.vue'
import { build } from '../lib/layout/fixtures/build'
import { fixedViewport } from '../lib/layout/fixtures/viewport'
import { graphs } from '../lib/layout/fixtures/graphs'

const GRAPH = build('A node', { parent: 1, child: 2, jump: 1 })
const A_CHILD = GRAPH.nodes.find((n) => n.relation === 'child')!.title

type PlexProps = InstanceType<typeof Plex>['$props']

const mountPlex = async (props: Partial<PlexProps> = {}) => {
  const plex = mount(Plex, {
    props: {
      graph: GRAPH,
      viewport: fixedViewport,
      ...props,
      look: { duration: 0, ...props.look },
    },
    attachTo: document.body,
  })
  await nextTick()
  return plex
}

const rightClick = (element: Element, pos = { x: 320, y: 240 }) => {
  const event = new MouseEvent('contextmenu', {
    clientX: pos.x,
    clientY: pos.y,
    button: 2,
    bubbles: true,
    cancelable: true,
  })
  element.dispatchEvent(event)
  return event
}

describe('a right-click on a node', () => {
  it('asks for a menu on the focus, which cannot be chosen at all', async () => {
    const plex = await mountPlex()
    const focus = plex.get('[aria-label^="A node"]')

    rightClick(focus.element)
    await plex.vm.$nextTick()

    const [request] = plex.emitted('menu') as [string, { x: number; y: number }, string][]
    expect(request?.[0]).toBe('focus')
    expect(request?.[1]).toStrictEqual({ x: 320, y: 240 })
    expect(request?.[2]).toBe('pointer')
    expect(plex.emitted('activate')).toBeUndefined()
  })

  it('asks for one on any other node too', async () => {
    const plex = await mountPlex()
    rightClick(plex.get(`[aria-label^="${A_CHILD}"]`).element)
    await plex.vm.$nextTick()

    const [request] = plex.emitted('menu') as [string, unknown, unknown][]
    expect(request?.[0]).not.toBe('focus')
  })

  it('refuses the menu the webview would draw for itself', async () => {
    const plex = await mountPlex()
    const event = rightClick(plex.get('[aria-label^="A node"]').element)
    expect(event.defaultPrevented).toBe(true)
  })

  it('leaves the webview its own menu everywhere else', async () => {
    // The suppression applies to the node only. Everywhere else, where the user
    // may copy or inspect what is under the pointer, the webview's own menu
    // opens.
    const plex = await mountPlex()
    const event = rightClick(plex.get('svg').element)
    expect(event.defaultPrevented).toBe(false)
    expect(plex.emitted('menu')).toBeUndefined()
  })
})

describe('a right-click on a node’s handle', () => {
  /** One plex unit to the pixel, since jsdom lays nothing out. */
  const stubMatrix = (element: SVGSVGElement) => {
    Object.defineProperty(element, 'getScreenCTM', {
      value: () => ({
        a: 1,
        b: 0,
        c: 0,
        d: 1,
        e: 600,
        f: 400,
        inverse: () => ({ a: 1, b: 0, c: 0, d: 1, e: -600, f: -400 }),
      }),
      configurable: true,
    })
    element.setPointerCapture = vi.fn()
    element.releasePointerCapture = vi.fn()
  }

  /** Offer the handle, then press it with the button given. */
  const press = async (button: number) => {
    const plex = await mountPlex()
    stubMatrix(plex.find('svg').element as SVGSVGElement)
    const node = plex.get('[aria-label^="A node"]')
    await node.trigger('pointerenter')

    const handle = node.get('.plex__handle')
    handle.element.dispatchEvent(
      new PointerEvent('pointerdown', {
        clientX: 600,
        clientY: 400,
        pointerId: 1,
        button,
        bubbles: true,
      }),
    )
    await plex.vm.$nextTick()
    return { plex, handle }
  }

  it('begins no gesture, and asks for a menu instead', async () => {
    // The handle appears on hover, on the trailing edge, which is where a
    // person aims.
    const { plex, handle } = await press(2)
    expect(plex.find('.plex__thread').exists()).toBe(false)

    rightClick(handle.element)
    await plex.vm.$nextTick()

    expect(plex.emitted('create')).toBeUndefined()
    expect(plex.emitted('link')).toBeUndefined()
    expect(plex.emitted('menu')).toHaveLength(1)
  })

  it('still begins one under the primary button', async () => {
    const { plex } = await press(0)
    expect(plex.find('.plex__thread').exists()).toBe(true)
  })
})

describe('asking for a menu from the keyboard', () => {
  const press = (key: string, shiftKey = false) => ({ key, shiftKey })

  it('answers Shift+F10 and the menu key, on the focus as on any other', async () => {
    const plex = await mountPlex()
    await plex.get('[aria-label^="A node"]').trigger('keydown', press('F10', true))
    await plex.get(`[aria-label^="${A_CHILD}"]`).trigger('keydown', press('ContextMenu'))

    const request = plex.emitted('menu') as [string, unknown, unknown][]
    expect(request).toHaveLength(2)
    expect(request[0]?.[0]).toBe('focus')
  })

  // A keypress has nowhere of its own to point, so it points at the middle of
  // the box it was pressed on.
  it('points at the middle of the box it was requested from', async () => {
    const plex = await mountPlex()
    const node = plex.get('[aria-label^="A node"]')
    node.element.getBoundingClientRect = () => new DOMRect(120, 40, 200, 80)

    await node.trigger('keydown', press('ContextMenu'))

    const [request] = plex.emitted('menu') as [string, { x: number; y: number }, string][]
    expect(request?.[1]).toStrictEqual({ x: 220, y: 80 })
  })

  it('puts the keyboard back on the node it was requested from', async () => {
    const plex = await mountPlex()
    const focus = plex.get('[aria-label^="A node"]')
    await focus.trigger('keydown', press('ContextMenu'))

    const [request] = plex.emitted('menu') as [string, unknown, string][]
    plex.vm.focusNode(request![0])
    expect(document.activeElement).toBe(focus.element)
  })

  it('says the keyboard opened it, which is what a menu starts on an item for', async () => {
    const plex = await mountPlex()
    await plex.get('[aria-label^="A node"]').trigger('keydown', press('F10', true))

    const [request] = plex.emitted('menu') as [string, unknown, string][]
    expect(request?.[2]).toBe('keyboard')
  })

  it('leaves F10 on its own, and Enter and the space bar to choosing', async () => {
    const plex = await mountPlex()
    const child = plex.get(`[aria-label^="${A_CHILD}"]`)
    await child.trigger('keydown', press('F10'))
    await child.trigger('keydown', press('Enter'))
    await child.trigger('keydown', press(' '))

    expect(plex.emitted('menu')).toBeUndefined()
    expect(plex.emitted('activate')).toHaveLength(2)
  })

  it('keeps Shift to itself only with F10, and not with a press', async () => {
    const plex = await mountPlex()
    const child = plex.get(`[aria-label^="${A_CHILD}"]`)
    await child.trigger('keydown', press('Enter', true))

    expect(plex.emitted('menu')).toBeUndefined()
    expect(plex.emitted('show')).toHaveLength(1)
  })

  it('is reachable, because every node is a tab stop', async () => {
    const plex = await mountPlex()
    expect(plex.get('[aria-label^="A node"]').attributes('tabindex')).toBe('0')
  })
})

describe('when the picture moves under a menu', () => {
  it('says a menu requested for on a node has nothing left to stand on', async () => {
    // The graph is re-fetched on every change and the nodes travel to
    // new relations; a menu is anchored where one of them was.
    const plex = await mountPlex()
    await plex.setProps({ graph: graphs.leaf })
    expect(plex.emitted('dismiss')).toHaveLength(1)
  })

  it('says nothing while the graph remains still', async () => {
    const plex = await mountPlex()
    await plex.setProps({ look: { duration: 200 } })
    expect(plex.emitted('dismiss')).toBeUndefined()
  })
})
