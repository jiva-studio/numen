/** The box around a frame, and whether two frames differ enough to be drawn again. */
import { describe, expect, it } from 'vitest'
import { getExtent, isFrameMoved, type PlexFrame } from './frame'
import type { PlacedNode } from './node'

const createNode = (id: string, box: Partial<PlacedNode> = {}): PlacedNode => ({
  id,
  title: id,
  relation: 'child',
  x: 0,
  y: 0,
  width: 100,
  height: 40,
  order: 0,
  opacity: 1,
  ...box,
})

const createFrame = (...nodes: PlacedNode[]): PlexFrame => ({
  nodes,
  edges: [],
  extent: getExtent(nodes),
  overflow: {},
})

describe('the extent of a frame', () => {
  it('reaches the farthest edge of a node on each side', () => {
    const nodes = [
      createNode('left', { x: -200 }),
      createNode('right', { x: 150, width: 60 }),
      createNode('wide', { width: 380 }),
      createNode('top', { y: -90 }),
      createNode('bottom', { y: 70, height: 100 }),
    ]

    expect(getExtent(nodes)).toStrictEqual({ minX: -250, minY: -110, maxX: 190, maxY: 120 })
  })
})

describe('a frame that moved', () => {
  const before = createFrame(createNode('one'), createNode('two', { x: 200 }))

  it('is not one with every node within a pixel of its place and size', () => {
    const after = createFrame(
      createNode('two', { x: 201, y: -1 }),
      createNode('one', { width: 101, height: 39 }),
    )

    expect(isFrameMoved(before, after)).toBe(false)
  })

  it.each([
    ['x', { x: 1.5 }],
    ['y', { y: -1.5 }],
    ['width', { width: 98 }],
    ['height', { height: 42 }],
  ])('is one with a node more than a pixel off in its %s', (_, box) => {
    const after = createFrame(createNode('one', box), createNode('two', { x: 200 }))

    expect(isFrameMoved(before, after)).toBe(true)
  })

  it('is one that holds another node, or one node fewer', () => {
    expect(isFrameMoved(before, createFrame(createNode('one')))).toBe(true)
    expect(
      isFrameMoved(before, createFrame(createNode('one'), createNode('three', { x: 200 }))),
    ).toBe(true)
  })
})
