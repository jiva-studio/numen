/** The relation a direction means, and the node a point falls on. */
import { describe, expect, it } from 'vitest'
import { arrangePlex } from '../arrange'
import { findNode, getRelationTowards } from './aim'
import { DEFAULT_OPTIONS, resolveOptions } from '../options'
import { build } from '../../fixtures/build'
import type { PlexFrame } from '../../frame'

const frame = arrangePlex(build('A node', { parent: 2, child: 4, jump: 2, sibling: 2 }))
const focus = frame.nodes.find((n) => n.relation === 'focus')!
const child = frame.nodes.find((n) => n.relation === 'child')!

describe('the relation a direction remains for', () => {
  it('reads the arrangement and not assuming which way is up', () => {
    const origin = { x: 0, y: 0 }
    const upside = resolveOptions({
      direction: { parent: 'down', child: 'up', jump: 'left', reference: 'left', sibling: 'right' },
    })

    expect(getRelationTowards(origin, { x: 0, y: -300 }, DEFAULT_OPTIONS)).toBe('parent')
    // Same gesture, arrangement inverted: up is where the children went.
    expect(getRelationTowards(origin, { x: 0, y: -300 }, upside)).toBe('child')
  })

  it('reads the axis a gesture went along, sideways being the harder ask', () => {
    const origin = { x: 0, y: 0 }
    expect(getRelationTowards(origin, { x: 40, y: 300 }, DEFAULT_OPTIONS)).toBe('child')
    expect(getRelationTowards(origin, { x: 300, y: 40 }, DEFAULT_OPTIONS)).toBe('sibling')
    expect(getRelationTowards(origin, { x: -300, y: 40 }, DEFAULT_OPTIONS)).toBe('jump')
  })

  it('counts a gesture exactly on the edge of the wedge as vertical', () => {
    const origin = { x: 0, y: 0 }
    const { verticalBias } = DEFAULT_OPTIONS.gesture
    expect(getRelationTowards(origin, { x: 10 * verticalBias, y: 10 }, DEFAULT_OPTIONS)).toBe(
      'child',
    )
    expect(getRelationTowards(origin, { x: 10 * verticalBias, y: -10 }, DEFAULT_OPTIONS)).toBe(
      'parent',
    )
    expect(getRelationTowards(origin, { x: 10 * verticalBias + 1, y: 10 }, DEFAULT_OPTIONS)).toBe(
      'sibling',
    )
  })

  it('reads a straight drag up or down as sideways to the right at a negative bias', () => {
    const origin = { x: 0, y: 0 }
    const backwards = resolveOptions({ gesture: { verticalBias: -1 } })
    expect(getRelationTowards(origin, { x: 0, y: 300 }, backwards)).toBe('sibling')
    expect(getRelationTowards(origin, { x: 0, y: -300 }, backwards)).toBe('sibling')
  })

  it('is nothing at all when the gesture went nowhere', () => {
    expect(getRelationTowards({ x: 5, y: 5 }, { x: 5, y: 5 }, DEFAULT_OPTIONS)).toBeNull()
  })

  it('counts a point further across than down as down, within the vertical bias', () => {
    // A note at the side of a wide group is further from the focus sideways than
    // it is downwards. Splitting the space on the diagonal would name it a jump,
    // and dragging towards where the children plainly are would miss them.
    const leftmost = { x: focus.x - 130, y: focus.y + 60 }
    expect(getRelationTowards(focus, leftmost, DEFAULT_OPTIONS)).toBe('child')

    const flat = resolveOptions({ gesture: { verticalBias: 1 } })
    expect(getRelationTowards(focus, leftmost, flat)).toBe('jump')
  })
})

describe('what a point lands on', () => {
  it('finds the node under it', () => {
    expect(findNode({ x: child.x, y: child.y }, frame)?.id).toBe(child.id)
    expect(findNode({ x: focus.x, y: focus.y }, frame)?.id).toBe(focus.id)
  })

  it('counts the border as inside, and a hair past it as out', () => {
    const edge = { x: child.x + child.width / 2, y: child.y }
    expect(findNode(edge, frame)?.id).toBe(child.id)
    expect(findNode({ x: edge.x + 0.001, y: edge.y }, frame)).toBeNull()
  })

  it('finds nothing in the space between', () => {
    expect(findNode({ x: 0, y: 4000 }, frame)).toBeNull()
  })
})
describe('the node under the pointer', () => {
  const origin = { x: 0, y: 0 }
  const createFrame = (...nodes: { id: string; opacity?: number }[]): PlexFrame => ({
    ...frame,
    nodes: nodes.map((node) => ({
      relation: 'child' as const,
      title: node.id,
      x: 0,
      y: 0,
      width: 100,
      height: 40,
      order: 0,
      opacity: 1,
      ...node,
    })),
  })

  it('is the last one drawn where two sit on top of each other', () => {
    // Partway through a move a departing node and an arriving one occupy the
    // same place. The one on top is the one the reader sees, so it is the one
    // they meant.
    expect(findNode(origin, createFrame({ id: 'under' }, { id: 'over' }))?.id).toBe('over')
  })

  it('is not one on its way in or out, however squarely it is under it', () => {
    // The rule that decides the click and the tab stop decides this too: a link
    // to a node the reader never saw is not the intended target of the gesture.
    expect(findNode(origin, createFrame({ id: 'leaving', opacity: 0.4 }))).toBeNull()
  })
})

describe('the relation a drag means among the allowed ones', () => {
  const origin = { x: 0, y: 0 }
  const left = { x: -300, y: 0 }

  it('keeps a leftward drag a jump when jump is allowed and reference is not', () => {
    expect(getRelationTowards(origin, left, DEFAULT_OPTIONS, ['parent', 'child', 'jump'])).toBe(
      'jump',
    )
  })

  it('picks the first allowed relation of a heading two relations share, in any table order', () => {
    const shared = resolveOptions({
      direction: { parent: 'down', child: 'up', jump: 'up', reference: 'left', sibling: 'right' },
    })
    const up = { x: 0, y: -300 }
    expect(getRelationTowards(origin, up, shared, ['jump'])).toBe('jump')
    expect(getRelationTowards(origin, up, shared, ['jump', 'child'])).toBe('jump')
    expect(getRelationTowards(origin, up, shared, ['child', 'jump'])).toBe('child')
  })

  it('answers nothing when no allowed relation lies that way', () => {
    expect(getRelationTowards(origin, left, DEFAULT_OPTIONS, ['parent'])).toBeNull()
  })
})
