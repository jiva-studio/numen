/** The room a node keeps for the widgets of plugins is as tall as they measure, and follows them when they change. */
import { effectScope, nextTick, ref, watchPostEffect } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useWidgetRooms } from './useWidgetRooms'
import { DEFAULT_OPTIONS, NO_ROOM } from '../../lib/layout/arrange'
import type { PlexNode } from '../../lib/plexGraph'

const node = (id: string): PlexNode => ({ id, title: id, relation: 'child' })

const createWidgets = (height: number) => {
  const element = document.createElement('div')
  const state = { height }
  element.getBoundingClientRect = () =>
    ({
      x: 0,
      y: 0,
      top: 0,
      left: 0,
      right: 100,
      bottom: state.height,
      width: 100,
      height: state.height,
    }) as DOMRect
  return { element, state }
}

let rings: (() => void)[] = []

beforeEach(() => {
  rings = []
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private readonly ring: ResizeObserverCallback) {}
      observe() {
        rings.push(() => this.ring([], this as unknown as ResizeObserver))
      }
      unobserve = vi.fn()
      disconnect = vi.fn()
    },
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

const setUp = () => {
  const scope = effectScope()
  return scope.run(() => useWidgetRooms(ref(DEFAULT_OPTIONS)))!
}

describe('the room of the widgets of a node', () => {
  it('is given to the arrangement only while some node has widgets', () => {
    const rooms = setUp()
    expect(rooms.getNodeRoom.value).toBeUndefined()

    rooms.setWidgets('a', 'above', createWidgets(30).element)

    expect(rooms.getNodeRoom.value).toBeDefined()
  })

  it('is as tall as the widgets over the node, as wide as a node, and none under it', () => {
    const rooms = setUp()

    rooms.setWidgets('a', 'above', createWidgets(30).element)

    expect(rooms.getNodeRoom.value?.(node('a'))).toStrictEqual({
      top: 30,
      bottom: 0,
      width: DEFAULT_OPTIONS.nodeSize.width,
    })
  })

  it('is as tall as the widgets under the node, and none over it', () => {
    const rooms = setUp()

    rooms.setWidgets('a', 'below', createWidgets(18).element)

    expect(rooms.getNodeRoom.value?.(node('a'))).toStrictEqual({
      top: 0,
      bottom: 18,
      width: DEFAULT_OPTIONS.nodeSize.width,
    })
  })

  it('keeps the two sides of one node apart', () => {
    const rooms = setUp()

    rooms.setWidgets('a', 'above', createWidgets(30).element)
    rooms.setWidgets('a', 'below', createWidgets(18).element)

    expect(rooms.getNodeRoom.value?.(node('a'))).toMatchObject({ top: 30, bottom: 18 })
  })

  it('is none, as wide as no node, for widgets that measure no height', () => {
    const rooms = setUp()

    rooms.setWidgets('a', 'below', createWidgets(0).element)

    expect(rooms.getNodeRoom.value).toBeUndefined()
    expect(rooms.getNodeRoom.value?.(node('a')) ?? NO_ROOM).toStrictEqual(NO_ROOM)
  })

  it('is none for a node whose widgets were not measured', () => {
    const rooms = setUp()

    rooms.setWidgets('a', 'above', createWidgets(30).element)

    expect(rooms.getNodeRoom.value?.(node('b'))).toStrictEqual(NO_ROOM)
  })

  it('is a new function for the arrangement once a measured height changes', () => {
    const rooms = setUp()
    const widgets = createWidgets(30)
    rooms.setWidgets('a', 'above', widgets.element)
    const before = rooms.getNodeRoom.value

    widgets.state.height = 52
    for (const ring of rings) ring()

    expect(rooms.getNodeRoom.value).not.toBe(before)
    expect(rooms.getNodeRoom.value?.(node('a'))).toMatchObject({ top: 52 })
  })

  it('is given back when the widgets of a node are taken away', () => {
    const rooms = setUp()
    rooms.setWidgets('a', 'above', createWidgets(30).element)

    rooms.setWidgets('a', 'above', null)

    expect(rooms.getNodeRoom.value).toBeUndefined()
  })
  it('is as wide as a node is drawn, wherever the options set that width', () => {
    const scope = effectScope()
    const options = ref({ ...DEFAULT_OPTIONS, nodeSize: { width: 210, height: 40 } })
    const rooms = scope.run(() => useWidgetRooms(options))!

    rooms.setWidgets('a', 'above', createWidgets(30).element)
    expect(rooms.getNodeRoom.value?.(node('a'))).toMatchObject({ width: 210 })

    options.value = { ...DEFAULT_OPTIONS, nodeSize: { width: 120, height: 40 } }
    expect(rooms.getNodeRoom.value?.(node('a'))).toMatchObject({ width: 120 })
  })

  it('is the height of the one group of a side, which holds all of its widgets', () => {
    const rooms = setUp()
    const group = createWidgets(64).element
    const first = document.createElement('span')
    const second = document.createElement('span')
    group.append(first, second)

    rooms.setWidgets('a', 'below', group)

    expect(rooms.getNodeRoom.value?.(node('a'))).toMatchObject({ top: 0, bottom: 64 })
  })
})

describe('the sides of the nodes reporting their widgets', () => {
  // Each side reports from an effect of its own, as the widgets of a node do after every render. A group measured
  // while it moves, as under a transform the screen animates, measures another height at each read.
  const createMovingWidgets = () => {
    const element = document.createElement('div')
    let height = 30
    element.getBoundingClientRect = () => ({ height: (height += 1) }) as DOMRect
    return element
  }

  it('re-runs no side when another side reports a new height', async () => {
    const rooms = setUp()
    const runs = { above: 0, below: 0 }
    const scope = effectScope()
    scope.run(() => {
      for (const side of ['above', 'below'] as const) {
        const element = createMovingWidgets()
        watchPostEffect(() => {
          runs[side] += 1
          rooms.setWidgets('a', side, element)
        })
      }
    })

    await nextTick()
    scope.stop()

    expect(runs).toStrictEqual({ above: 1, below: 1 })
  })

  it('re-runs no side when another side reports that it has loaded', async () => {
    const rooms = setUp()
    let runs = 0
    const scope = effectScope()
    scope.run(() => {
      watchPostEffect(() => {
        runs += 1
        rooms.setReady('a', 'above', true)
      })
    })
    await nextTick()

    rooms.setReady('a', 'below', true)
    await nextTick()
    scope.stop()

    expect(runs).toBe(1)
  })
})
