/**
 * A note keeps the room it is given over and under its pill, the focus too, and the arrangement
 * keeps every other note out of that room.
 */
import { describe, expect, it } from 'vitest'
import { arrangePlex, type ArrangeInput } from './arrange'
import { graphs } from '../fixtures/graphs'
import { build } from '../fixtures/build'
import { findOverlaps, getFootprint, isOverlapping, type Footprint } from '../fixtures/footprints'
import { NO_ROOM, type NodeRoom } from './layout/placement'
import type { PlexFrame } from '../frame'
import type { PlacedNode } from '../node'
import type { PlexGraph, PlexNode } from '../../plexGraph'

type Rooms = (node: PlexNode, index?: number) => NodeRoom

const byTitle = (node: PlexNode): number => 40 + node.title.length * 7

const arrange = (
  graph: PlexGraph,
  viewport?: { width: number; height: number },
  room?: Rooms,
): PlexFrame => {
  const input: ArrangeInput = {
    measure: byTitle,
    ...(viewport ? { options: { viewport } } : {}),
    ...(room ? { room } : {}),
  }
  return arrangePlex(graph, input)
}

const namesUnder: Rooms = (node) =>
  node.relation === 'focus' ? NO_ROOM : { top: 0, bottom: 56, width: 90 }

const namesOverParents: Rooms = (node) =>
  node.relation === 'parent' ? { top: 60, bottom: 0, width: 90 } : NO_ROOM

const getNamesRoomOf: Rooms = (node, index = 0) =>
  node.relation === 'focus'
    ? NO_ROOM
    : { top: index % 2 === 0 ? 0 : 28, bottom: index % 3 === 0 ? 0 : 42, width: 80 }

const roomsByIndex = (graph: PlexGraph): Rooms => {
  const order = new Map(graph.nodes.map((node, index) => [node.id, index]))
  return (node) => getNamesRoomOf(node, order.get(node.id))
}

const getFootprints = (graph: PlexGraph, frame: PlexFrame, rooms: Rooms): Footprint[] => {
  const nodes = new Map(graph.nodes.map((node) => [node.id, node]))
  return frame.nodes.map((placed) => getFootprint(placed, rooms(nodes.get(placed.id)!)))
}

const getPillTop = (node: PlacedNode): number => node.y - node.height / 2
const getPillBottom = (node: PlacedNode): number => node.y + node.height / 2

describe('names under the notes of a relation', () => {
  const window = { width: 2400, height: 1400 }

  it('places two children in one column at least a pill and its names apart', () => {
    const graph = build('A note', { child: 9 })
    const pillHeight = arrange(graph, window).nodes[1]!.height

    const children = arrange(graph, window, namesUnder).nodes.filter((n) => n.relation === 'child')

    for (const [index, a] of children.entries()) {
      for (const b of children.slice(index + 1)) {
        const isSharingColumn = Math.abs(a.x - b.x) < (a.width + b.width) / 2
        if (isSharingColumn) {
          expect(Math.abs(a.y - b.y)).toBeGreaterThanOrEqual(pillHeight + 56 - 1e-6)
        }
      }
    }
  })
})

describe('names over the parents', () => {
  const window = { width: 900, height: 700 }

  it('keep every other pill out of the strip over a parent', () => {
    const graph = build('A note', { parent: 12 })

    const frame = arrange(graph, window, namesOverParents)

    for (const parent of frame.nodes.filter((node) => node.relation === 'parent')) {
      const strip = {
        id: `${parent.id}/names`,
        minX: parent.x - 45,
        maxX: parent.x + 45,
        minY: parent.y - parent.height / 2 - 60,
        maxY: parent.y - parent.height / 2,
      }
      const covering = frame.nodes
        .filter((other) => other.id !== parent.id)
        .filter((other) => isOverlapping(strip, getFootprint(other)))
      expect(covering.map((node) => node.id)).toEqual([])
    }
  })
})

describe('names in every fixture', () => {
  const windows = [
    { width: 2400, height: 1400 },
    { width: 1200, height: 800 },
    { width: 700, height: 600 },
  ]

  it.each(Object.entries(graphs))('never have a pill of another note on them in %s', (_, graph) => {
    const rooms = roomsByIndex(graph)
    for (const window of windows) {
      const frame = arrange(graph, window, rooms)
      expect(findOverlaps(getFootprints(graph, frame, rooms))).toEqual([])
    }
  })
})

describe('names counted against the window', () => {
  const window = { width: 700, height: 600 }
  const graph = build('A note', { parent: 3, child: 8, jump: 3, sibling: 3 })

  it('show no more notes than the same graph without names', () => {
    const withoutNames = arrange(graph, window)
    const named = arrange(graph, window, namesUnder)

    expect(named.nodes.length).toBeLessThanOrEqual(withoutNames.nodes.length)
  })
})

describe('a pill with names', () => {
  it.each([
    ['under its notes', namesUnder],
    ['over its parents', namesOverParents],
  ])('is the pill it is without, and its lines end at it, with names %s', (_, rooms) => {
    const graph = build('A note', { parent: 2, child: 6 })
    const window = { width: 2400, height: 1400 }
    const withoutNames = arrange(graph, window)

    const frame = arrange(graph, window, rooms)

    for (const node of frame.nodes) {
      const same = withoutNames.nodes.find((one) => one.id === node.id)!
      expect([node.width, node.height]).toEqual([same.width, same.height])
    }
    const byId = new Map(frame.nodes.map((node) => [node.id, node]))
    const distance = (point: { x: number; y: number }, node: PlacedNode) =>
      Math.hypot(
        Math.max(Math.abs(point.x - node.x) - node.width / 2, 0),
        Math.max(Math.abs(point.y - node.y) - node.height / 2, 0),
      )
    for (const edge of frame.edges) {
      expect(distance(edge.fromPoint, byId.get(edge.from)!)).toBeLessThanOrEqual(2)
      expect(distance(edge.toPoint, byId.get(edge.to)!)).toBeLessThanOrEqual(2)
    }
  })
})

describe('a group that fits the window by area', () => {
  it('is visible whole when its names are under every note', () => {
    const frame = arrange(
      build('Thermodynamics', { child: 25 }),
      { width: 2400, height: 1400 },
      namesUnder,
    )
    expect(frame.overflow).toStrictEqual({})
  })

  it('is visible whole in a window of the size the names leave room for', () => {
    const frame = arrange(
      build('Thermodynamics', { child: 25 }),
      { width: 1570, height: 1440 },
      namesUnder,
    )
    expect(frame.overflow).toStrictEqual({})
  })
})

const withRooms =
  (rooms: Partial<Record<PlexNode['relation'], NodeRoom>>): Rooms =>
  (node) =>
    rooms[node.relation] ?? NO_ROOM

const WIDGETS_OF_FOCUS: NodeRoom = { top: 160, bottom: 72, width: 0 }

const relatives = (frame: PlexFrame, relation: PlexNode['relation']) =>
  frame.nodes.filter((node) => node.relation === relation)

const getFocus = (frame: PlexFrame): PlacedNode =>
  frame.nodes.find((node) => node.relation === 'focus')!

describe('the room of the focus', () => {
  const graph = build('A note', { parent: 3, child: 7 })

  it('keeps every child below the focus by its bottom room and the top room of the child', () => {
    const rooms = withRooms({ focus: WIDGETS_OF_FOCUS, child: { top: 12, bottom: 0, width: 0 } })

    const frame = arrange(graph, undefined, rooms)

    const focus = getFocus(frame)
    const children = relatives(frame, 'child')
    expect(children).toHaveLength(7)
    for (const child of children) {
      expect(getPillTop(child) - getPillBottom(focus)).toBeGreaterThanOrEqual(72 + 12 - 1e-6)
    }
  })

  it('keeps every parent above the focus by its top room and the bottom room of the parent', () => {
    const rooms = withRooms({ focus: WIDGETS_OF_FOCUS, parent: { top: 0, bottom: 20, width: 0 } })

    const frame = arrange(graph, undefined, rooms)

    const focus = getFocus(frame)
    const parents = relatives(frame, 'parent')
    expect(parents).toHaveLength(3)
    for (const parent of parents) {
      expect(getPillTop(focus) - getPillBottom(parent)).toBeGreaterThanOrEqual(160 + 20 - 1e-6)
    }
  })

  it('leaves the parents where they are when only the bottom of the focus has room', () => {
    const without = arrange(graph)

    const frame = arrange(graph, undefined, withRooms({ focus: { top: 0, bottom: 72, width: 0 } }))

    expect(relatives(frame, 'parent').map((node) => node.y)).toStrictEqual(
      relatives(without, 'parent').map((node) => node.y),
    )
  })

  it('leaves the children where they are when only the top of the focus has room', () => {
    const without = arrange(graph)

    const frame = arrange(graph, undefined, withRooms({ focus: { top: 160, bottom: 0, width: 0 } }))

    expect(relatives(frame, 'child').map((node) => node.y)).toStrictEqual(
      relatives(without, 'child').map((node) => node.y),
    )
  })

  it('keeps the focus at the center of the frame', () => {
    const focus = getFocus(arrange(graph, undefined, withRooms({ focus: WIDGETS_OF_FOCUS })))

    expect([focus.x, focus.y]).toStrictEqual([0, 0])
  })
})

describe('a focus with no room measured', () => {
  const graph = build('A note', { parent: 3, child: 7, sibling: 2 })

  it('keeps the spacing around it when only the other notes have room', () => {
    const rooms = withRooms({ child: { top: 0, bottom: 30, width: 0 } })

    const frame = arrange(graph, undefined, rooms)

    expect(getFocus(frame).y).toBe(0)
    expect(relatives(frame, 'parent').map((node) => node.y)).toStrictEqual(
      relatives(arrange(graph), 'parent').map((node) => node.y),
    )
  })
})

const PILL_WIDTH = 120
const CHILD_COUNT = 6

const unevenChildren: PlexGraph = {
  nodes: [
    { id: 'focus', title: 'Focus', relation: 'focus' },
    ...Array.from({ length: CHILD_COUNT }, (_, index): PlexNode => ({
      id: `child-${index}`,
      title: `Child ${index}`,
      relation: 'child',
    })),
  ],
  edges: Array.from({ length: CHILD_COUNT }, (_, index) => ({
    from: 'focus',
    to: `child-${index}`,
  })),
}

const unevenRoom: Rooms = (node) => {
  if (node.relation === 'focus') return { top: 0, bottom: 0, width: PILL_WIDTH }
  const index = Number(node.id.split('-')[1])
  return { top: index === 0 ? 70 : 10, bottom: index === 1 ? 90 : 20, width: PILL_WIDTH }
}

const arrangeUneven = (alignToGrid: boolean) =>
  arrangePlex(unevenChildren, {
    options: { alignToGrid, viewport: { width: 1600, height: 1200 } },
    measure: () => PILL_WIDTH,
    room: unevenRoom,
  }).nodes.filter((node) => node.relation === 'child')

const rowsOf = (nodes: readonly PlacedNode[]) => [...new Set(nodes.map((node) => node.y))]

describe('aligning the notes to a grid', () => {
  it('puts the pills of one row at one height', () => {
    expect(rowsOf(arrangeUneven(true)).length).toBeLessThan(rowsOf(arrangeUneven(false)).length)
  })

  it('leaves no footprints overlapping', () => {
    const footprints = arrangeUneven(true).map((node) => getFootprint(node, unevenRoom(node)))

    expect(findOverlaps(footprints)).toStrictEqual([])
  })

  it('does not line pills up when off', () => {
    const [first, second] = arrangeUneven(false)

    expect(first!.y - second!.y).not.toBe(0)
  })
})
