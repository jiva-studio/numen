/** A tall narrow window with a wide focus: a side block takes the height of the window above and below the focus. */
import { describe, expect, it } from 'vitest'
import { arrangePlex } from './arrange'
import type { PlexGraph, PlexNode, PlexRelation } from '../../plexGraph'

const WINDOW = { width: 912.234, height: 1320.125 }
const SCALE = 1.2

const WIDTHS: Readonly<Record<PlexRelation | 'focus', readonly number[]>> = {
  focus: [450 / 1.22],
  parent: [120, 140],
  child: [110, 150, 100, 172, 130, 90, 160, 120],
  jump: [120, 172, 100, 140, 150],
  reference: [172, 172, 160, 172, 150, 172],
  sibling: [100, 120, 110, 165, 172.7],
}

function createGraph(): { graph: PlexGraph; widths: Map<string, number> } {
  const nodes: PlexNode[] = []
  const widths = new Map<string, number>()
  for (const [relation, list] of Object.entries(WIDTHS)) {
    list.forEach((width, index) => {
      const id = `${relation}-${index}`
      widths.set(id, width)
      nodes.push({ id, title: id, relation: relation as PlexRelation | 'focus' } as PlexNode)
    })
  }
  return { graph: { nodes, edges: [] } as unknown as PlexGraph, widths }
}

describe('a tall narrow window with a wide focus', () => {
  const { graph, widths } = createGraph()
  const frame = arrangePlex(graph, {
    options: {
      viewport: WINDOW,
      margin: 19.19,
      nodeSize: { width: 172.73, height: 25.85 },
      focusSize: { width: 450, height: 64.6 },
      gap: 16 * SCALE,
      lineGap: 20 * SCALE,
      focusGap: 56 * SCALE,
      minWidth: 72 * SCALE,
    },
    measure: (node) => widths.get(node.id) ?? 0,
    room: (node) =>
      node.relation === 'focus'
        ? { top: 0, bottom: 0, width: 0 }
        : { top: 0, bottom: 48, width: 120 },
  })
  it('shows every sibling, since their block takes the height of the window above and below the focus', () => {
    expect(frame.overflow.sibling).toBeUndefined()
  })
})
