/**
 * A note keeps room for the names over and under its pill, and the arrangement keeps every
 * other note out of that room.
 */
import { describe, expect, it } from 'vitest'
import { arrangePlex, type ArrangeInput } from './arrange'
import { graphs } from '../fixtures/graphs'
import { build } from '../fixtures/build'
import type { PlexFrame } from '../frame'
import type { PlacedNode } from '../node'
import type { PlexGraph, PlexNode } from '../../plexGraph'

interface Room {
  top: number
  bottom: number
  width: number
}
type Rooms = (node: PlexNode, index?: number) => Room

const NONE: Room = { top: 0, bottom: 0, width: 0 }
const byTitle = (node: PlexNode): number => 40 + node.title.length * 7

const arrange = (
  graph: PlexGraph,
  viewport?: { width: number; height: number },
  room?: Rooms,
): PlexFrame => {
  const input: ArrangeInput & { room?: Rooms } = {
    measure: byTitle,
    ...(viewport ? { options: { viewport } } : {}),
    ...(room ? { room } : {}),
  }
  return arrangePlex(graph, input)
}

const namesUnder: Rooms = (node) =>
  node.relation === 'focus' ? NONE : { top: 0, bottom: 56, width: 90 }

const namesOverParents: Rooms = (node) =>
  node.relation === 'parent' ? { top: 60, bottom: 0, width: 90 } : NONE

const getNamesRoomOf: Rooms = (node, index = 0) =>
  node.relation === 'focus'
    ? NONE
    : { top: index % 2 === 0 ? 0 : 28, bottom: index % 3 === 0 ? 0 : 42, width: 80 }

const roomsByIndex = (graph: PlexGraph): Rooms => {
  const order = new Map(graph.nodes.map((node, index) => [node.id, index]))
  return (node) => getNamesRoomOf(node, order.get(node.id))
}

interface Footprint {
  id: string
  minX: number
  maxX: number
  minY: number
  maxY: number
}

const getFootprint = (node: PlacedNode, room: Room): Footprint => {
  const width = Math.max(node.width, room.width)
  return {
    id: node.id,
    minX: node.x - width / 2,
    maxX: node.x + width / 2,
    minY: node.y - node.height / 2 - room.top,
    maxY: node.y + node.height / 2 + room.bottom,
  }
}

const isOverlapping = (a: Footprint, b: Footprint): boolean =>
  a.minX < b.maxX - 1e-6 &&
  b.minX < a.maxX - 1e-6 &&
  a.minY < b.maxY - 1e-6 &&
  b.minY < a.maxY - 1e-6

const getFootprints = (graph: PlexGraph, frame: PlexFrame, rooms: Rooms): Footprint[] => {
  const nodes = new Map(graph.nodes.map((node) => [node.id, node]))
  return frame.nodes.map((placed) => getFootprint(placed, rooms(nodes.get(placed.id)!)))
}

const getFootprintOverlaps = (footprints: readonly Footprint[]): string[] =>
  footprints.flatMap((a, index) =>
    footprints
      .slice(index + 1)
      .filter((b) => isOverlapping(a, b))
      .map((b) => `${a.id} / ${b.id}`),
  )

describe('a frame with no room reserved', () => {
  it.each(Object.entries(graphs))(
    'is the frame of %s as it was, with no room and with a room of zeros',
    (_, graph) => {
      const window = { width: 1200, height: 800 }

      expect(arrange(graph, window, () => NONE)).toStrictEqual(arrange(graph, window))
      expect(arrange(graph, undefined, () => NONE)).toStrictEqual(arrange(graph))
    },
  )
})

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
        .filter((other) => isOverlapping(strip, getFootprint(other, NONE)))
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
      expect(getFootprintOverlaps(getFootprints(graph, frame, rooms))).toEqual([])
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
