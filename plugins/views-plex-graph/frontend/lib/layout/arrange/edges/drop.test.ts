/** What a drag away from a node evaluates to, worked out without a pointer. */
import { describe, expect, it } from 'vitest'
import { arrangePlex } from '../arrange'
import { getDropRelation, getRelationWithoutDirection, resolveDrop } from './drop'
import { DEFAULT_OPTIONS } from '../options'
import { build } from '../../fixtures/build'
import type { PlexFrame } from '../../frame'
import type { PlexRelation } from '../../../plexGraph'

const ALLOWED: readonly PlexRelation[] = ['parent', 'child', 'jump']

const frame = arrangePlex(build('A node', { parent: 2, child: 4, jump: 2, sibling: 2 }))
const focus = frame.nodes.find((n) => n.relation === 'focus')!
const child = frame.nodes.find((n) => n.relation === 'child')!

const drop = (from: string, point: { x: number; y: number }, relations = ALLOWED) =>
  resolveDrop({ frame, options: DEFAULT_OPTIONS, from, point, relations })

describe('dropping on nothing makes a node', () => {
  it('above the focus, a parent; below it, a child', () => {
    expect(drop(focus.id, { x: 0, y: -4000 })).toStrictEqual({
      kind: 'create',
      from: focus.id,
      relation: 'parent',
    })
    expect(drop(focus.id, { x: 0, y: 4000 })).toStrictEqual({
      kind: 'create',
      from: focus.id,
      relation: 'child',
    })
  })

  it('reads the direction from the node it started at, not from the middle', () => {
    // Straight up from a child is still above *it*, though it is below the
    // focus. A rule written against the center would call this a child.
    const above = { x: child.x, y: child.y - 4000 }
    expect(drop(child.id, above)).toStrictEqual({
      kind: 'create',
      from: child.id,
      relation: 'parent',
    })
  })

  it('does nothing towards a relation the caller did not allow', () => {
    // A sibling is another of the parent's children — not a relationship
    // anybody can make directly — so the story leaves it out.
    expect(drop(focus.id, { x: 4000, y: 0 })).toBeNull()
    expect(drop(focus.id, { x: 4000, y: 0 }, [...ALLOWED, 'sibling'])).toStrictEqual({
      kind: 'create',
      from: focus.id,
      relation: 'sibling',
    })
  })
})

describe('dropping on a node makes a link', () => {
  it('names both ends and the relation between them', () => {
    expect(drop(focus.id, { x: child.x, y: child.y })).toStrictEqual({
      kind: 'link',
      from: focus.id,
      to: child.id,
      relation: 'child',
    })
  })

  it('takes the direction from the node landed on, not the exact point', () => {
    // Anywhere inside the box is the same landing, so a link does not change
    // its meaning depending on which corner the pointer stopped in.
    // Half a pixel in, so a height that is not a whole number does not round the corner out.
    const corner = { x: child.x - child.width / 2 + 0.5, y: child.y + child.height / 2 - 0.5 }
    expect(drop(focus.id, corner)).toStrictEqual(drop(focus.id, { x: child.x, y: child.y }))
  })

  it('does nothing when it lands back where it started', () => {
    expect(drop(focus.id, { x: focus.x, y: focus.y })).toBeNull()
  })
})

describe('a gesture from a node that is not there', () => {
  it('evaluates to nothing', () => {
    expect(drop('nobody', { x: 0, y: 400 })).toBeNull()
  })
})

describe('the relation something dragged in evaluates to', () => {
  const VIEWPORT = { width: 1200, height: 800 }
  const THRESHOLD = 8

  const getRelationAt = (
    point: { x: number; y: number },
    overrides: Partial<Parameters<typeof getDropRelation>[0]> = {},
  ) =>
    getDropRelation({
      frame,
      options: DEFAULT_OPTIONS,
      viewport: VIEWPORT,
      point,
      relations: ALLOWED,
      threshold: THRESHOLD,
      ...overrides,
    })

  it('is a parent above the focus, a child below it, and a jump to the side', () => {
    expect(getRelationAt({ x: focus.x, y: focus.y - 300 })).toBe('parent')
    expect(getRelationAt({ x: focus.x, y: focus.y + 300 })).toBe('child')
    expect(getRelationAt({ x: focus.x - 500, y: focus.y })).toBe('jump')
  })

  it('is nothing towards a relation the caller did not allow', () => {
    const adjacentPoint = { x: focus.x + 500, y: focus.y }
    expect(getRelationAt(adjacentPoint)).toBeNull()
    expect(getRelationAt(adjacentPoint, { relations: [...ALLOWED, 'sibling'] })).toBe('sibling')
  })

  it('is measured from the focus, wherever the focus is drawn', () => {
    // The layout is drawn about its focus, and a rule written against the
    // window center would give the same answer for a layout that never moved.
    const shifted: PlexFrame = {
      ...frame,
      nodes: frame.nodes.map((node) => ({ ...node, x: node.x + 300 })),
    }
    expect(getRelationAt({ x: 0, y: 0 }, { frame: shifted })).toBe('jump')
    expect(getRelationAt({ x: 0, y: 0 })).toBeNull()
  })

  it('is nothing until the pointer remains clear of a focus drawn off the middle', () => {
    const shifted: PlexFrame = {
      ...frame,
      nodes: frame.nodes.map((node) => ({ ...node, x: node.x + 300, y: node.y + 200 })),
    }
    const where = { x: 300, y: 200 }
    expect(getRelationAt({ x: where.x, y: where.y + THRESHOLD - 1 }, { frame: shifted })).toBeNull()
    expect(getRelationAt({ x: where.x, y: where.y + THRESHOLD }, { frame: shifted })).toBe('child')
  })

  it('is nothing past the edge of the window, and a relation on it', () => {
    expect(getRelationAt({ x: focus.x, y: 400 })).toBe('child')
    expect(getRelationAt({ x: focus.x, y: 401 })).toBeNull()
    expect(getRelationAt({ x: -600, y: focus.y })).toBe('jump')
    expect(getRelationAt({ x: -601, y: focus.y })).toBeNull()
  })

  it('is nothing until the pointer remains clear of the focus', () => {
    expect(getRelationAt({ x: focus.x, y: focus.y + THRESHOLD - 1 })).toBeNull()
    expect(getRelationAt({ x: focus.x, y: focus.y + THRESHOLD })).toBe('child')
  })

  it('is nothing where there is no focus to measure from', () => {
    const nowhere: PlexFrame = {
      ...frame,
      nodes: frame.nodes.filter((node) => node.relation !== 'focus'),
    }
    expect(getRelationAt({ x: focus.x, y: focus.y + 300 }, { frame: nowhere })).toBeNull()
  })
})

describe('dragging to the left with references on the board', () => {
  const VIEWPORT = { width: 1200, height: 800 }
  const five = arrangePlex(
    build('A node', { parent: 2, child: 4, jump: 2, reference: 2, sibling: 2 }),
  )
  const centre = five.nodes.find((n) => n.relation === 'focus')!
  const left = { x: centre.x - 900, y: centre.y }
  const upperLeft = { x: centre.x - 900, y: centre.y - 200 }
  const lowerLeft = { x: centre.x - 900, y: centre.y + 200 }

  it('is no relation to the left when only a child may be made', () => {
    expect(
      resolveDrop({
        frame: five,
        options: DEFAULT_OPTIONS,
        from: centre.id,
        point: left,
        relations: ['child'],
      }),
    ).toBeNull()
    expect(
      getDropRelation({
        frame: five,
        options: DEFAULT_OPTIONS,
        viewport: VIEWPORT,
        point: { x: centre.x - 500, y: centre.y },
        relations: ['child'],
        threshold: 8,
      }),
    ).toBeNull()
  })

  it('never yields a reference, however the drag runs', () => {
    const points = [
      left,
      upperLeft,
      lowerLeft,
      { x: centre.x, y: centre.y - 300 },
      { x: centre.x + 500, y: centre.y },
    ]
    for (const point of points) {
      const drop = resolveDrop({
        frame: five,
        options: DEFAULT_OPTIONS,
        from: centre.id,
        point,
        relations: ['parent', 'child', 'jump', 'sibling'],
      })
      expect(drop?.relation).not.toBe('reference')
    }
  })
})

describe('a leftward drag where only a jump is allowed', () => {
  it('never turns a leftward drag into a reference when only jump is allowed', () => {
    const frame = arrangePlex(build('A node', { child: 2, jump: 2 }))
    const focus = frame.nodes.find((n) => n.relation === 'focus')!
    const drop = resolveDrop({
      frame,
      options: DEFAULT_OPTIONS,
      from: focus.id,
      point: { x: focus.x - 400, y: focus.y },
      relations: ['jump'],
    })
    expect(drop).toEqual({ kind: 'create', from: focus.id, relation: 'jump' })
  })
})

describe('a press that moves nowhere', () => {
  it('means a child where one is allowed, and the first allowed relation where none is', () => {
    expect(getRelationWithoutDirection(['parent', 'jump', 'child'])).toBe('child')
    expect(getRelationWithoutDirection(['jump', 'parent'])).toBe('jump')
  })

  it('means nothing where no relation is allowed', () => {
    expect(getRelationWithoutDirection([])).toBeNull()
  })
})
