/** A frame that keeps the notes an arrangement showed puts each of them where that arrangement put it, and cuts and counts those their grown rooms leave no window for. */
import { describe, expect, it } from 'vitest'
import { arrangePlex } from './arrange'
import { getFootprint, getFootprintCenterY } from './layout/placement'
import type { PlexGraph, PlexNode, PlexRelation } from '../../plexGraph'

const COUNTS: Readonly<Record<string, number>> = { parent: 3, sibling: 6, child: 10, reference: 24 }
const WINDOWS = [
  { width: 600, height: 300 },
  { width: 800, height: 500 },
  { width: 1200, height: 800 },
]

const byTitle = (node: PlexNode): number => 40 + node.title.length * 7
const roomOf = (node: PlexNode) =>
  node.relation === 'focus' ? { top: 0, bottom: 0, width: 90 } : { top: 0, bottom: 56, width: 90 }

function createGraph(): PlexGraph {
  const nodes: PlexNode[] = [{ id: 'focus', title: 'Thermodynamics', relation: 'focus' }]
  for (const [relation, count] of Object.entries(COUNTS)) {
    for (let index = 0; index < count; index++) {
      const title = 'Abcdefghijklmnopqrstuv'.slice(0, 8 + ((index * 7) % 13))
      nodes.push({ id: `${relation}-${index}`, title, relation: relation as PlexRelation })
    }
  }
  return { nodes, edges: [] }
}

const getPositions = (frame: ReturnType<typeof arrangePlex>) =>
  frame.nodes.map(({ id, x, y, width, height }) => ({ id, x, y, width, height }))

describe.each(WINDOWS)('a window of $width by $height', (viewport) => {
  const graph = createGraph()
  const given = { options: { viewport }, measure: byTitle, room: roomOf }
  const candidates = new Set(
    arrangePlex(graph, { ...given, room: undefined }).nodes.map((n) => n.id),
  )
  const first = arrangePlex(graph, { ...given, only: candidates })
  const shown = new Set(first.nodes.map((node) => node.id))

  it('shows fewer notes than the arrangement without rooms offered', () => {
    expect(shown.size).toBeLessThanOrEqual(candidates.size)
  })

  it('puts every note where the arrangement that showed it put it, when the inputs are the same', () => {
    const again = arrangePlex(graph, { ...given, only: candidates, keep: shown })

    expect(getPositions(again)).toStrictEqual(getPositions(first))
    expect(again.overflow).toStrictEqual(first.overflow)
  })

  it('shows none of the notes it cut when their rooms grow', () => {
    const taller = (node: PlexNode) => {
      const room = roomOf(node)
      return { ...room, bottom: room.bottom + 80 }
    }

    const again = arrangePlex(graph, { ...given, room: taller, only: candidates, keep: shown })

    expect(again.nodes.every((node) => shown.has(node.id))).toBe(true)
  })
})

const VIEWPORT = { width: 1000, height: 600 }
const TAG_ROW = 24
const NAME_LINE = 18
const WIDTH = 120

function createChildren(): PlexGraph {
  const nodes: PlexNode[] = [{ id: 'focus', title: 'Gears case 15', relation: 'focus' }]
  for (let index = 0; index < 20; index++) {
    nodes.push({ id: `child-${index}`, title: `Gear ${index}`, relation: 'child' })
  }
  return { nodes, edges: nodes.slice(1).map((node) => ({ from: 'focus', to: node.id })) }
}

const createRowsRoom = (tagRows: number, nameLines: number) => (node: PlexNode) =>
  node.relation === 'focus'
    ? { top: 0, bottom: 0, width: WIDTH }
    : { top: nameLines * NAME_LINE, bottom: tagRows * TAG_ROW, width: WIDTH }

const findOutside = (
  frame: ReturnType<typeof arrangePlex>,
  room: ReturnType<typeof createRowsRoom>,
) =>
  frame.nodes
    .filter((node) => node.relation !== 'focus')
    .filter((node) => {
      const footprint = getFootprint(node, room(node))
      const y = getFootprintCenterY(node.y, room(node))
      return (
        Math.abs(node.x) + footprint.width / 2 > VIEWPORT.width / 2 ||
        Math.abs(y) + footprint.height / 2 > VIEWPORT.height / 2
      )
    })
    .map((node) => node.id)

describe('a focus with twenty children whose widgets grow after they were shown', () => {
  const graph = createChildren()
  const given = { options: { viewport: VIEWPORT }, measure: () => WIDTH }
  const small = createRowsRoom(1, 0)
  const grown = createRowsRoom(2, 2)
  const candidates = new Set(
    arrangePlex(graph, { ...given, room: undefined }).nodes.map((n) => n.id),
  )
  const first = arrangePlex(graph, { ...given, room: small, only: candidates })
  const shown = new Set(first.nodes.map((node) => node.id))
  const again = arrangePlex(graph, { ...given, room: grown, only: candidates, keep: shown })

  it('cuts children when the widgets have grown', () => {
    expect(again.nodes.length - 1).toBeLessThan(20)
  })

  it('leaves no shown note outside the window', () => {
    expect(findOutside(again, grown)).toStrictEqual([])
  })

  it('counts every child that is not shown', () => {
    const children = again.nodes.filter((node) => node.relation === 'child').length

    expect(again.overflow.child ?? 0).toBe(20 - children)
  })

  it('shows only notes the former arrangement showed', () => {
    expect(again.nodes.every((node) => shown.has(node.id))).toBe(true)
  })
})
