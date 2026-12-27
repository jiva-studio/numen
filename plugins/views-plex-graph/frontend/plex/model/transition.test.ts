/** A manually driven clock: no waiting, no flakiness. */
import { effectScope, ref } from 'vue'
import { describe, expect, it } from 'vitest'
import {
  usePlexTransition as baseUsePlexTransition,
  type Clock,
  type PlexTransitionOptions,
} from './transition'
import { arrangePlex, NO_ROOM, type ArrangeInput, type Placement } from '../../lib/layout/arrange'
import { clusters } from '../../lib/layout/arrange/layout/clusters'
import { build } from '../../lib/layout/fixtures/build'
import { graphs } from '../../lib/layout/fixtures/graphs'
import { stubClock } from '../../fixtures/clock'
import type { PlacedNode } from '../../lib/layout/node'
import type { PlexGraph } from '../../lib/plexGraph'

const usePlexTransition = (
  graph: () => PlexGraph,
  input: () => ArrangeInput | undefined,
  duration: () => number,
  clock?: Clock,
) =>
  baseUsePlexTransition(
    graph,
    input,
    clock !== undefined ? { getDuration: duration, clock } : { getDuration: duration },
  )

function inScope<T>(build: () => T): T {
  const scope = effectScope()
  const value = scope.run(build)
  if (!value) throw new Error('unreachable')
  return value
}

const getNode = (nodes: readonly PlacedNode[], id: string) => nodes.find((node) => node.id === id)

describe('a movement stepped by hand', () => {
  it('starts where it was and arrives where it was sent', async () => {
    const world = stubClock()
    const current = ref<PlexGraph>(graphs.typical)

    const { frame, isMoving } = inScope(() =>
      usePlexTransition(
        () => current.value,
        () => undefined,
        () => 400,
        world.clock,
      ),
    )

    expect(isMoving.value).toBe(false)
    expect(getNode(frame.value.nodes, 'child-0')).toBeDefined()

    current.value = graphs.leaf
    await Promise.resolve()

    world.tick(0)
    expect(isMoving.value).toBe(true)
    // The old picture is still on screen at the first frame.
    expect(getNode(frame.value.nodes, 'child-0')).toBeDefined()

    world.tick(200)
    expect(isMoving.value).toBe(true)

    world.tick(400)
    expect(isMoving.value).toBe(false)
    expect(getNode(frame.value.nodes, 'child-0')).toBeUndefined()
    expect(getNode(frame.value.nodes, 'parent-0')).toBeDefined()
  })

  it('measures from the first frame, not from when it was requested', async () => {
    // A backgrounded tab hands the first callback a stale timestamp.
    const world = stubClock()
    const current = ref<PlexGraph>(graphs.typical)
    const { isMoving } = inScope(() =>
      usePlexTransition(
        () => current.value,
        () => undefined,
        () => 400,
        world.clock,
      ),
    )

    current.value = graphs.leaf
    await Promise.resolve()

    world.tick(10_000) // first frame, long after the request
    expect(isMoving.value).toBe(true)
    world.tick(10_200)
    expect(isMoving.value).toBe(true)
    world.tick(10_400)
    expect(isMoving.value).toBe(false)
  })

  it('re-aims mid-movement and not queueing', async () => {
    const world = stubClock()
    const current = ref<PlexGraph>(graphs.typical)
    const { frame } = inScope(() =>
      usePlexTransition(
        () => current.value,
        () => undefined,
        () => 400,
        world.clock,
      ),
    )

    current.value = graphs.leaf
    await Promise.resolve()
    world.tick(0)
    world.tick(100)

    current.value = graphs.diamond
    await Promise.resolve()
    expect(world.cancelled.length).toBeGreaterThan(0)

    world.tick(200)
    world.tick(600)
    expect(getNode(frame.value.nodes, 'focus')?.title).toBe('Recursive CTE')
  })
})

describe('a graph and an input that change together', () => {
  /** The real placement, counting how often the arrangement asks it. */
  const createCountingPlacement = () => {
    const counter = { placed: 0 }
    const placement: Placement = {
      name: clusters.name,
      place: (...args) => {
        counter.placed += 1
        return clusters.place(...args)
      },
    }
    return { counter, placement }
  }

  const PLACED_FOR_ONE_ARRANGEMENT = (() => {
    const { counter, placement } = createCountingPlacement()
    arrangePlex(graphs.leaf, { placement })
    return counter.placed
  })()

  const setUp = () => {
    const world = stubClock()
    const current = ref<PlexGraph>(graphs.typical)
    const room = ref<ArrangeInput['room']>(undefined)
    const { counter, placement } = createCountingPlacement()
    inScope(() =>
      usePlexTransition(
        () => current.value,
        () => ({ room: room.value, placement }),
        () => 400,
        world.clock,
      ),
    )
    counter.placed = 0
    return { current, room, counter, world }
  }

  it('are arranged once', async () => {
    const { current, room, counter } = setUp()

    current.value = graphs.leaf
    room.value = () => ({ ...NO_ROOM, bottom: 10 })
    await Promise.resolve()

    expect(counter.placed).toBeGreaterThan(0)
    expect(counter.placed).toBe(PLACED_FOR_ONE_ARRANGEMENT)
  })

  it('are arranged once for the graph alone, and once for the input alone', async () => {
    const { current, room, counter, world } = setUp()

    current.value = graphs.leaf
    await Promise.resolve()
    room.value = () => NO_ROOM
    await Promise.resolve()
    world.tick(0)

    expect(counter.placed).toBe(2 * PLACED_FOR_ONE_ARRANGEMENT)
  })
})

describe('when nothing should move', () => {
  it('arrives at once when it is given no time to move in', async () => {
    const world = stubClock()
    const current = ref<PlexGraph>(graphs.typical)
    const { frame, isMoving } = inScope(() =>
      usePlexTransition(
        () => current.value,
        () => undefined,
        () => 0,
        world.clock,
      ),
    )

    current.value = graphs.leaf
    await Promise.resolve()

    expect(world.pending).toBe(false)
    expect(isMoving.value).toBe(false)
    expect(getNode(frame.value.nodes, 'child-0')).toBeUndefined()
  })

  it('arrives at once when given no time', async () => {
    const world = stubClock()
    const current = ref<PlexGraph>(graphs.typical)
    const { frame } = inScope(() =>
      usePlexTransition(
        () => current.value,
        () => undefined,
        () => 0,
        world.clock,
      ),
    )

    current.value = graphs.leaf
    await Promise.resolve()

    expect(world.pending).toBe(false)
    expect(getNode(frame.value.nodes, 'child-0')).toBeUndefined()
  })
})

describe('a change to the arrangement is a movement too', () => {
  it('travels to a new density and not jumping to it', async () => {
    const world = stubClock()
    const input = ref({ options: { maxPerCluster: 5 } })
    const { isMoving } = inScope(() =>
      usePlexTransition(
        () => graphs.crowded,
        () => input.value,
        () => 400,
        world.clock,
      ),
    )

    input.value = { options: { maxPerCluster: 3 } }
    await Promise.resolve()
    world.tick(0)
    expect(isMoving.value).toBe(true)
  })
})

describe('when the component is disposed', () => {
  it('stops asking to be called back', async () => {
    const world = stubClock()
    const current = ref<PlexGraph>(graphs.typical)
    const scope = effectScope()
    scope.run(() =>
      usePlexTransition(
        () => current.value,
        () => undefined,
        () => 400,
        world.clock,
      ),
    )

    current.value = graphs.leaf
    await Promise.resolve()
    world.tick(0)
    expect(world.pending).toBe(true)

    scope.stop()
    expect(world.cancelled.length).toBeGreaterThan(0)
    expect(world.pending).toBe(false)
  })
})

describe('what counts as a change to the arrangement', () => {
  const measure = () => 100
  const measureLabel = () => 10
  const base: ArrangeInput = {
    placement: clusters,
    measure,
    measureLabel,
    labelType: { ascent: 3, descent: 1, xHeight: 2 },
    options: {
      viewport: { width: 800, height: 600 },
      margin: 8,
      maxPerCluster: 20,
      minWidth: 60,
      gap: 10,
      lineGap: 10,
      focusGap: 40,
      nodeSize: { width: 120, height: 30 },
      focusSize: { width: 150, height: 40 },
    },
  }
  const withOptions = (changed: NonNullable<ArrangeInput['options']>): ArrangeInput => ({
    ...base,
    options: { ...base.options, ...changed },
  })

  const changes: readonly (readonly [string, ArrangeInput])[] = [
    ['the placement', { ...base, placement: { ...clusters } }],
    ['the viewport width', withOptions({ viewport: { width: 900, height: 600 } })],
    ['the viewport height', withOptions({ viewport: { width: 800, height: 700 } })],
    ['the margin', withOptions({ margin: 12 })],
    ['the notes allowed in a group', withOptions({ maxPerCluster: 4 })],
    ['the narrowest box', withOptions({ minWidth: 70 })],
    ['the gap', withOptions({ gap: 14 })],
    ['the gap between lines', withOptions({ lineGap: 14 })],
    ['the gap to the focus', withOptions({ focusGap: 50 })],
    ['the width of a node', withOptions({ nodeSize: { width: 130, height: 30 } })],
    ['the height of a node', withOptions({ nodeSize: { width: 120, height: 32 } })],
    ['the width of the focus', withOptions({ focusSize: { width: 160, height: 40 } })],
    ['the height of the focus', withOptions({ focusSize: { width: 150, height: 44 } })],
    ['how a title is measured', { ...base, measure: () => 90 }],
    ['how a label is measured', { ...base, measureLabel: () => 12 }],
    ['how deep a label stands', { ...base, labelType: { ascent: 5, descent: 1, xHeight: 2 } }],
    [
      'how high its lowercase letters are',
      { ...base, labelType: { ascent: 3, descent: 1, xHeight: 3 } },
    ],
  ]

  it.each(changes)('is %s', async (_name, changed) => {
    const world = stubClock()
    const input = ref<ArrangeInput>(base)
    const { isMoving } = inScope(() =>
      usePlexTransition(
        () => graphs.typical,
        () => input.value,
        () => 400,
        world.clock,
      ),
    )

    input.value = changed
    await Promise.resolve()

    expect(isMoving.value).toBe(true)
  })

  it('is not a change when the same settings are passed again', async () => {
    const world = stubClock()
    const input = ref<ArrangeInput>(base)
    const { isMoving } = inScope(() =>
      usePlexTransition(
        () => graphs.typical,
        () => input.value,
        () => 400,
        world.clock,
      ),
    )

    input.value = { ...base, options: { ...base.options } }
    await Promise.resolve()

    expect(isMoving.value).toBe(false)
  })

  it('is seen from an arrangement that carries no options at all', async () => {
    const world = stubClock()
    const input = ref<ArrangeInput>({})
    const { isMoving } = inScope(() =>
      usePlexTransition(
        () => graphs.typical,
        () => input.value,
        () => 400,
        world.clock,
      ),
    )

    input.value = { placement: { ...clusters } }
    await Promise.resolve()

    expect(isMoving.value).toBe(true)
  })

  it('is seen from options that name no sizes', async () => {
    const world = stubClock()
    const input = ref<ArrangeInput>({ options: { gap: 10 } })
    const { isMoving } = inScope(() =>
      usePlexTransition(
        () => graphs.typical,
        () => input.value,
        () => 400,
        world.clock,
      ),
    )

    input.value = { options: { gap: 12 } }
    await Promise.resolve()

    expect(isMoving.value).toBe(true)
  })
})

describe('a movement that was not requested', () => {
  it('does not cancel a callback when nothing was waiting for one', async () => {
    const world = stubClock()
    const current = ref<PlexGraph>(graphs.typical)
    inScope(() =>
      usePlexTransition(
        () => current.value,
        () => undefined,
        () => 0,
        world.clock,
      ),
    )

    current.value = graphs.leaf
    await Promise.resolve()

    expect(world.cancelled).toEqual([])
  })

  it('does not cancel a callback when the component goes with no movement under way', () => {
    const world = stubClock()
    const scope = effectScope()
    scope.run(() =>
      usePlexTransition(
        () => graphs.typical,
        () => undefined,
        () => 400,
        world.clock,
      ),
    )

    scope.stop()

    expect(world.cancelled).toEqual([])
  })
})

describe('a change of the rooms that moves no node', () => {
  it('starts no movement and leaves the frame as it is', async () => {
    const world = stubClock()
    const room = ref<ArrangeInput['room']>(undefined)
    const { frame, isMoving } = inScope(() =>
      usePlexTransition(
        () => graphs.typical,
        () => ({ room: room.value }),
        () => 400,
        world.clock,
      ),
    )
    const arranged = frame.value

    room.value = () => ({ ...NO_ROOM })
    await Promise.resolve()
    world.tick(0)

    expect(isMoving.value).toBe(false)
    expect(frame.value).toBe(arranged)
  })

  it('starts a movement when a node moves by more than a pixel', async () => {
    const world = stubClock()
    const room = ref<ArrangeInput['room']>(undefined)
    const { isMoving } = inScope(() =>
      usePlexTransition(
        () => graphs.typical,
        () => ({ room: room.value }),
        () => 400,
        world.clock,
      ),
    )

    room.value = () => ({ ...NO_ROOM, bottom: 60 })
    await Promise.resolve()
    world.tick(0)

    expect(isMoving.value).toBe(true)
  })
})

describe('widgets that grow after the notes were shown', () => {
  const children = Array.from({ length: 20 }, (_, index) => ({
    id: `child-${index}`,
    title: `Gear ${index}`,
    relation: 'child' as const,
  }))
  const graph: PlexGraph = {
    nodes: [{ id: 'focus', title: 'Gears case 15', relation: 'focus' }, ...children],
    edges: children.map((node) => ({ from: 'focus', to: node.id })),
  }
  const roomOf =
    (top: number, bottom: number): NonNullable<ArrangeInput['room']> =>
    (node) =>
      node.relation === 'focus' ? NO_ROOM : { top, bottom, width: 120 }

  const measure = () => 120

  it('keeps every shown note inside the window and counts the notes left out', async () => {
    const world = stubClock()
    const viewport = { width: 1000, height: 600 }
    const room = ref(roomOf(0, 24))
    const { frame } = inScope(() =>
      usePlexTransition(
        () => graph,
        () => ({ options: { viewport }, measure, room: room.value }),
        () => 0,
        world.clock,
      ),
    )

    room.value = roomOf(36, 48)
    await Promise.resolve()
    world.tick(0)

    const shown = frame.value.nodes.filter((node) => node.relation === 'child')

    const outside = shown.filter(
      (node) => Math.abs(node.y) + node.height / 2 + 48 > viewport.height / 2,
    )
    expect(outside).toStrictEqual([])
    expect(frame.value.overflow.child).toBe(20 - shown.length)
  })
})

describe('the widget slots that draw nothing', () => {
  const arrangeOnce = (
    graph: PlexGraph,
    input: ArrangeInput,
    options: Partial<PlexTransitionOptions>,
  ) => {
    const scope = effectScope()
    const result = scope.run(() =>
      baseUsePlexTransition(
        () => graph,
        () => input,
        { getDuration: () => 0, clock: stubClock().clock, ...options },
      ),
    )
    if (!result) throw new Error('unreachable')
    const { frame } = result
    scope.stop()
    return frame.value
  }

  const shapes: Record<string, PlexGraph> = {
    typical: graphs.typical,
    crowded: graphs.crowded,
    overcrowded: graphs.overcrowded,
    labelled: graphs.labelledRows,
    family: build('Watershed', { parent: 3, child: 4, jump: 3, reference: 2, sibling: 2 }),
    many: build('Hub', { parent: 12, child: 30, jump: 12, reference: 12, sibling: 12 }),
  }

  const viewports = [
    { width: 1200, height: 1200 },
    { width: 800, height: 500 },
    { width: 420, height: 700 },
  ]

  describe.each(Object.entries(shapes))('in the plex of %s', (_name, graph) => {
    describe.each([false, true])('with alignToGrid %s', (alignToGrid) => {
      it.each(viewports)(
        'leave the plex as it is without them, in a window of $width x $height',
        (viewport) => {
          const input: ArrangeInput = { options: { viewport, alignToGrid } }
          const bare = arrangeOnce(graph, input, {})
          const empty = arrangeOnce(graph, input, { hasWidgets: () => true, isReady: () => true })

          expect(empty.nodes.length).toBeGreaterThan(0)
          expect(empty).toStrictEqual(bare)
        },
      )
    })
  })
})
