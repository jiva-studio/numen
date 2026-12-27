/** The look settings, as the arrangement turns them into boxes and gaps. */
import { describe, expect, it } from 'vitest'
import { arrangePlex } from './arrange'
import type { PlexOptionsInput } from './options'
import { graphs } from '../fixtures/graphs'
import { build } from '../fixtures/build'
import type { PlacedNode } from '../node'
import type { PlexFrame } from '../frame'
import type { PlexGraph, PlexNode } from '../../plexGraph'

const byTitle = (node: PlexNode): number => 40 + node.title.length * 7

const LARGE = { width: 1200, height: 800 }

/** A focus with a title short enough that its pill is never at its widest. */
const shortFocus: PlexGraph = {
  nodes: [
    { id: 'focus', title: 'Ports', relation: 'focus' },
    { id: 'parent-0', title: 'Software architecture', relation: 'parent' },
    { id: 'child-0', title: 'Domain', relation: 'child' },
    { id: 'child-1', title: 'Adapter', relation: 'child' },
    { id: 'jump-0', title: 'Onion architecture', relation: 'jump' },
  ],
  edges: [
    { from: 'parent-0', to: 'focus' },
    { from: 'focus', to: 'child-0' },
    { from: 'focus', to: 'child-1' },
    { from: 'jump-0', to: 'focus' },
  ],
}

const getFocus = (frame: PlexFrame): PlacedNode => {
  const focus = frame.nodes.find((node) => node.relation === 'focus')
  if (!focus) throw new Error('unreachable: every frame places a focus')
  return focus
}

const getNeighbors = (frame: PlexFrame): PlacedNode[] =>
  frame.nodes.filter((node) => node.relation !== 'focus')

const getBoxes = (nodes: readonly PlacedNode[]) =>
  nodes.map((node) => [node.id, node.width, node.height] as const)

function isOverlapping(a: PlacedNode, b: PlacedNode): boolean {
  return (
    Math.abs(a.x - b.x) < (a.width + b.width) / 2 - 1e-9 &&
    Math.abs(a.y - b.y) < (a.height + b.height) / 2 - 1e-9
  )
}

const countOverlaps = (frame: PlexFrame): number =>
  frame.nodes.reduce(
    (count, a, index) =>
      count + frame.nodes.slice(index + 1).filter((b) => isOverlapping(a, b)).length,
    0,
  )

const getChildSeparation = (frame: PlexFrame): number => {
  const children = frame.nodes.filter((node) => node.relation === 'child')
  let smallest = Infinity
  children.forEach((a, index) => {
    for (const b of children.slice(index + 1)) {
      const sideways = Math.abs(a.x - b.x) - (a.width + b.width) / 2
      const lengthways = Math.abs(a.y - b.y) - (a.height + b.height) / 2
      smallest = Math.min(smallest, Math.max(sideways, lengthways))
    }
  })
  return smallest
}

const arrange = (
  graph: PlexGraph,
  options: PlexOptionsInput = {},
  viewport: { width: number; height: number } | undefined = LARGE,
) => arrangePlex(graph, { options: { ...options, viewport }, measure: byTitle })

describe('the default look', () => {
  const frame = arrange(graphs.typical)
  const byId = new Map(frame.nodes.map((node) => [node.id, node]))

  it('draws the focus pill 1.22 times as tall as a neighbor, and at most 1.22 times as wide as the widest neighbor', () => {
    const focus = getFocus(frame)
    const neighbor = byId.get('parent-0')!

    expect(focus.height).toBeCloseTo(neighbor.height * 1.22, 6)
    expect(focus.width).toBeCloseTo(144 * 1.22, 6)
  })
})

describe('Pill padding, top and bottom', () => {
  it('makes every box taller by twice the difference at the designed type', () => {
    const low = arrange(graphs.typical, { padding: { inline: 10, block: 2 } })
    const high = arrange(graphs.typical, { padding: { inline: 10, block: 12 } })
    const lowById = new Map(low.nodes.map((node) => [node.id, node]))

    for (const node of getNeighbors(high)) {
      expect(node.height - lowById.get(node.id)!.height, node.id).toBeCloseTo(20, 6)
    }
  })

  it('makes the focus taller by twice the difference times Focus size', () => {
    const options = { focusScale: 1.5 }
    const low = arrange(graphs.typical, { ...options, padding: { inline: 10, block: 2 } })
    const high = arrange(graphs.typical, { ...options, padding: { inline: 10, block: 12 } })

    expect(getFocus(high).height - getFocus(low).height).toBeCloseTo(30, 6)
  })
})

describe('Focus size', () => {
  const small = arrange(shortFocus, { focusScale: 1 })
  const large = arrange(shortFocus, { focusScale: 2 })

  it('draws the focus as tall as a neighbor at 1', () => {
    expect(getFocus(small).height).toBeCloseTo(getNeighbors(small)[0]!.height, 6)
  })

  it('draws the focus pill twice as tall and twice as wide at 2 as at 1', () => {
    expect(getFocus(large).height).toBeCloseTo(2 * getFocus(small).height, 6)
    expect(getFocus(large).width).toBeCloseTo(2 * getFocus(small).width, 6)
  })

  it('leaves every neighbor box as it was', () => {
    const sort = (boxes: ReturnType<typeof getBoxes>) =>
      [...boxes].sort(([a], [b]) => a.localeCompare(b))
    expect(sort(getBoxes(getNeighbors(large)))).toStrictEqual(sort(getBoxes(getNeighbors(small))))
  })

  it('keeps a large focus inside a small window', () => {
    const viewport = { width: 420, height: 300 }
    const focus = getFocus(arrange(graphs.typical, { focusScale: 2.5 }, viewport))

    expect(focus.width / 2).toBeLessThanOrEqual(viewport.width / 2)
    expect(focus.height / 2).toBeLessThanOrEqual(viewport.height / 2)
  })

  it('lets no box overlap another at the largest focus', () => {
    expect(countOverlaps(arrange(graphs.typical, { focusScale: 2.5 }))).toBe(0)
  })
})

describe('Room around a note', () => {
  const crowd = build('A note', { parent: 2, child: 8, jump: 3, sibling: 2 })

  it('moves neighboring boxes farther apart in a large window', () => {
    const viewport = { width: 4000, height: 3000 }
    const close = getChildSeparation(arrange(crowd, { room: 0 }, viewport))
    const sparse = getChildSeparation(arrange(crowd, { room: 20 }, viewport))

    expect(close).toBeLessThan(Infinity)
    expect(sparse).toBeGreaterThan(close)
  })

  it('keeps every box clear of every other at the widest room', () => {
    expect(countOverlaps(arrange(crowd, { room: 40 }, { width: 4000, height: 3000 }))).toBe(0)
  })

  it('moves the boxes apart where no window limits them', () => {
    const unlimited = (room: number) =>
      getChildSeparation(arrangePlex(crowd, { options: { room }, measure: byTitle }))
    const close = unlimited(0)
    const sparse = unlimited(20)

    // The room is kept on both sides of a box, so the separation grows by twice the room.
    expect(Math.abs(sparse - close - 40)).toBeLessThanOrEqual(1)
  })

  it('shrinks with the gaps in a tight window, and still lets no box overlap', () => {
    const tight = { width: 700, height: 500 }
    const frame = arrange(build('A note', { child: 12 }), { room: 20 }, tight)
    const separation = getChildSeparation(frame)

    expect(separation).toBeLessThan(16 + 2 * 20)
    expect(countOverlaps(frame)).toBe(0)
  })
})
