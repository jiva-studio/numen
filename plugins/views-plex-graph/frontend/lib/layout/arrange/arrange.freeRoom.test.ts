/** A note is dropped only when its block does not fit the window: a side block may take the full height of the window. */
import { describe, expect, it } from 'vitest'
import { arrangePlex } from './arrange'
import type { PlexGraph, PlexNode, PlexRelation } from '../../plexGraph'

const COUNTS: Readonly<Record<string, number>> = {
  parent: 3,
  sibling: 5,
  child: 4,
  reference: 24,
  jump: 2,
}
const WINDOW = { width: 800, height: 900 }
const ROOM = { top: 0, bottom: 56, width: 90 }
const NO_ROOM = { top: 0, bottom: 0, width: 0 }

const byTitle = (node: PlexNode): number => 40 + node.title.length * 7
const roomOf = (node: PlexNode) => (node.relation === 'focus' ? NO_ROOM : ROOM)

function createGraph(): PlexGraph {
  const nodes: PlexNode[] = [{ id: 'focus', title: 'Thermodynamics', relation: 'focus' }]
  for (const [relation, count] of Object.entries(COUNTS)) {
    for (let index = 0; index < count; index++) {
      const title = 'Abcdefghijklmnopqrstuv'.slice(0, 14 + ((index * 7) % 9))
      nodes.push({ id: `${relation}-${index}`, title, relation: relation as PlexRelation })
    }
  }
  return { nodes, edges: [] } as unknown as PlexGraph
}

describe('an 800×900 window with 24 references and 5 siblings', () => {
  const frame = arrangePlex(createGraph(), {
    options: { viewport: WINDOW },
    measure: byTitle,
    room: roomOf,
  })

  it('shows every sibling', () => {
    expect(frame.overflow.sibling).toBeUndefined()
  })
})
