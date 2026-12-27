/** The rules of a single node: its handle, its scale, its name and the roles a gesture gives it. */
import { describe, expect, it } from 'vitest'
import { HANDLE_STROKE } from './handle'
import {
  createAriaLabel,
  getHandle,
  getNextGestureRoles,
  getScale,
  getTitleRoom,
  HANDLE_RADIUS,
  type GestureRole,
  type PlacedNode,
} from './node'

const createNode = (overrides: Partial<PlacedNode> = {}): PlacedNode => ({
  id: 'one',
  title: 'A node',
  relation: 'child',
  x: 0,
  y: 0,
  width: 100,
  height: 36,
  order: 0,
  opacity: 1,
  ...overrides,
})

const BEYOND = 2 * HANDLE_RADIUS + HANDLE_STROKE

describe('the handle of a node', () => {
  it('is on the trailing edge of a pill', () => {
    expect(getHandle(createNode())).toStrictEqual({ x: 50, y: 0 })
  })

  it('is beyond the trailing edge of a node without a pill', () => {
    expect(getHandle(createNode(), false)).toStrictEqual({ x: 50 + HANDLE_RADIUS, y: 0 })
  })

  it('is on the trailing side while its disc fits inside the window', () => {
    const node = createNode({ x: 400 - 50 - BEYOND })

    expect(getHandle(node, false, 800).x).toBe(50 + HANDLE_RADIUS)
  })

  it('is on the leading side of a node without a pill when its disc would leave the window', () => {
    const node = createNode({ x: 400 - 50 - BEYOND + 1 })

    expect(getHandle(node, false, 800)).toStrictEqual({ x: -(50 + HANDLE_RADIUS), y: 0 })
  })

  it('is on the edge of a pill, whatever the window', () => {
    const node = createNode({ x: 400 - 50 })

    expect(getHandle(node, true, 800)).toStrictEqual({ x: 50, y: 0 })
  })
})

describe('the scale of a node', () => {
  it('is how many times taller than a note at rest it is drawn', () => {
    expect(getScale(54, 36)).toBe(1.5)
  })

  it('is one for a node no taller than a note at rest, and where that height is not known', () => {
    expect(getScale(18, 36)).toBe(1)
    expect(getScale(54, 0)).toBe(1)
  })
})

describe('the accessible name of a node', () => {
  it('is its title and its relation, and Untitled where it has no title', () => {
    expect(createAriaLabel(createNode())).toBe('A node, child')
    expect(createAriaLabel(createNode({ title: '' }))).toBe('Untitled, child')
  })
})

describe('the room of a title', () => {
  const settled = { width: 150, height: 54 }
  const getRoom = (overrides: Partial<Parameters<typeof getTitleRoom>[0]> = {}) =>
    getTitleRoom({
      node: createNode({ settled }),
      boxWidth: 100,
      scale: 1,
      restHeight: 36,
      isGhost: false,
      ...overrides,
    })

  it('is the box at the scale it is drawn at where the node is not moving', () => {
    expect(getRoom({ node: createNode(), boxWidth: 120, scale: 1.5 })).toBe(80)
  })

  it('is the box a moving node settles in, at the scale it settles at', () => {
    expect(getRoom()).toBe(100)
  })

  it('is the whole width a ghost settles in', () => {
    expect(getRoom({ isGhost: true })).toBe(150)
  })

  it('is the box that is drawn where that is wider than the node', () => {
    expect(getRoom({ boxWidth: 180, scale: 1.5 })).toBe(120)
  })
})

describe('the gesture roles of the nodes', () => {
  const nodes = [createNode({ id: 'one' }), createNode({ id: 'two' })]
  const getOpenRole = (): GestureRole => 'open'

  it('keeps the same map while no role changes', () => {
    const roles = getNextGestureRoles(nodes, getOpenRole, undefined)

    expect([...roles]).toEqual([
      ['one', 'open'],
      ['two', 'open'],
    ])
    expect(getNextGestureRoles(nodes, getOpenRole, roles)).toBe(roles)
  })

  it('gives a new map when a role changes or a node leaves', () => {
    const roles = getNextGestureRoles(nodes, getOpenRole, undefined)
    const changed = getNextGestureRoles(
      nodes,
      (node) => (node.id === 'two' ? 'target' : 'open'),
      roles,
    )

    expect(changed.get('two')).toBe('target')
    expect(getNextGestureRoles(nodes.slice(0, 1), getOpenRole, roles).size).toBe(1)
  })
})
