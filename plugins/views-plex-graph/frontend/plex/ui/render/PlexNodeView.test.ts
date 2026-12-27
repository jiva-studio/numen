/**
 * What a node draws and announces to a screen reader, and which gesture on it is reported. The
 * rules of a press are tested in `press.test.ts`, the place of the handle in `node.test.ts`.
 *
 * jsdom has no `:focus-visible`, so keyboard focus is never visible on a node here, and
 * the handle it offers the keyboard is covered by `Plex.stories.ts`.
 */
import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import PlexNodeView from './PlexNodeView.vue'
import { DEFAULT_BEHAVIOR } from '../../model/behavior'
import type { ExpandedBox } from '../../model/sizing/expansion'
import { EXPANSION_DURATION } from '../../model/sizing/expansionDuration'
import { stubClock } from '../../../fixtures/clock'
import { HANDLE_RADIUS, type GestureRole, type PlacedNode } from '../../../lib/layout/node'
import type { PlexNodeRelation } from '../../../lib/plexGraph'

const createNode = (overrides: Partial<PlacedNode> = {}): PlacedNode => ({
  id: 'one',
  title: 'A node',
  relation: 'child',
  x: 0,
  y: 0,
  width: 144,
  height: 36,
  order: 0,
  opacity: 1,
  ...overrides,
})

const mountNode = (overrides: Partial<PlacedNode> = {}) =>
  mount(PlexNodeView, { props: { node: createNode(overrides) } })

const hover = async (node: ReturnType<typeof mountNode>) => {
  await node.trigger('pointerenter')
  return node
}

describe('a node that is not fully there', () => {
  const halfway = { opacity: 0.4 }

  it('is not stopped at by tab, and is not announced', () => {
    const node = mountNode(halfway)
    expect(node.attributes('tabindex')).toBe('-1')
    expect(node.attributes('aria-hidden')).toBe('true')
  })
})

describe('the node in focus', () => {
  it('is stopped at by tab, and is announced', () => {
    // A menu is requested from wherever keyboard focus is, and the note being read is
    // the most likely one to request it.
    const node = mountNode({ relation: 'focus' })
    expect(node.attributes('tabindex')).toBe('0')
    expect(node.attributes('aria-hidden')).toBeUndefined()
    expect(node.attributes('role')).toBe('img')
  })
})

describe('a node that can be chosen', () => {
  it('is chosen by a click', async () => {
    const node = mountNode()
    await node.trigger('click')
    expect(node.emitted('activate')).toHaveLength(1)
  })

  it('is chosen by Enter and by the space bar', async () => {
    const node = mountNode()
    await node.trigger('keydown', { key: 'Enter' })
    await node.trigger('keydown', { key: ' ' })
    expect(node.emitted('activate')).toHaveLength(2)
  })

  it('is a tab stop, and is announced as something to press', () => {
    const node = mountNode()
    expect(node.attributes('tabindex')).toBe('0')
    expect(node.attributes('role')).toBe('button')
    expect(node.attributes('aria-label')).toBe('A node, child')
  })
})

describe('a node requested for on its own', () => {
  it('is requested for by a double click, to be drawn where the reader is', async () => {
    const node = mountNode()
    await node.trigger('dblclick')
    expect(node.emitted('show')).toStrictEqual([['current']])
  })
})

describe('the handle', () => {
  it('is not there until a pointer is, and ends when it exits', async () => {
    const node = mountNode()
    expect(node.find('.plex__handle').exists()).toBe(false)

    await hover(node)
    expect(node.find('.plex__handle').exists()).toBe(true)

    await node.trigger('pointerleave')
    expect(node.find('.plex__handle').exists()).toBe(false)
  })

  it('stays while the focus travels from the node onto it', async () => {
    const node = await hover(mountNode())
    const disc = node.get('.plex__handle').element
    await node.trigger('focusout', { relatedTarget: disc })
    await node.trigger('pointerleave')
    expect(node.find('.plex__handle').exists()).toBe(true)
  })

  it('goes when the focus leaves the node altogether', async () => {
    const node = await hover(mountNode())
    await node.trigger('focusout', { relatedTarget: document.body })
    await node.trigger('pointerleave')
    expect(node.find('.plex__handle').exists()).toBe(false)
  })

  it('is not offered where reaching out is not on offer', async () => {
    const node = mount(PlexNodeView, { props: { node: createNode(), gestureRole: 'closed' } })
    await node.trigger('pointerenter')
    expect(node.find('.plex__handle').exists()).toBe(false)
  })

  it('is not offered by a node that is on its way in or out', async () => {
    const node = await hover(mountNode({ opacity: 0.4 }))
    expect(node.find('.plex__handle').exists()).toBe(false)
  })

  it('stays put once a gesture has left from it, hand or no hand', () => {
    // The pointer is somewhere else entirely by then, dragging the thread.
    const node = mount(PlexNodeView, { props: { node: createNode(), gestureRole: 'source' } })
    expect(node.find('.plex__handle').exists()).toBe(true)
  })

  it('initiates drag gesture without selecting node', async () => {
    const node = await hover(mountNode())
    await node.get('.plex__handle').trigger('pointerdown')
    expect(node.emitted('reach')).toHaveLength(1)
    expect(node.emitted('activate')).toBeUndefined()
  })

  it('does not draw the node out when it is pressed twice', async () => {
    const node = await hover(mountNode())
    await node.get('.plex__handle').trigger('dblclick')
    expect(node.emitted('show')).toBeUndefined()
  })
})

describe('the handle against the box it is drawn at', () => {
  it('is on the trailing edge of the pill, at its vertical middle', async () => {
    const node = await hover(mountNode())
    const box = node.get('.plex__box')

    expect([box.attributes('x'), box.attributes('width')]).toStrictEqual(['-72', '144'])
    expect([box.attributes('y'), box.attributes('height')]).toStrictEqual(['-18', '36'])
    expect(node.get('.plex__handle-at').attributes('transform')).toBe('translate(72 0)')
  })
})

describe('the icon', () => {
  it('is whatever the slot was handed, and sits alongside the title', () => {
    const node = mount(PlexNodeView, {
      props: { node: createNode() },
      slots: { icon: '<i class="glyph" />' },
    })
    const title = node.get('.plex__title')
    expect(title.find('.plex__icon .glyph').exists()).toBe(true)
    expect(title.get('.plex__title-text').text()).toBe('A node')
  })

  it('takes up no room at all when the slot is left empty', () => {
    expect(mountNode().find('.plex__icon').exists()).toBe(false)
  })
})

describe('a node that is not there yet', () => {
  const mountGhost = () =>
    mount(PlexNodeView, {
      props: { node: createNode({ title: 'parent', relation: 'parent' }), gestureRole: 'ghost' },
    })

  it('is not a tab stop and is not announced: it has no name and no role', () => {
    const ghost = mountGhost()
    expect(ghost.attributes('tabindex')).toBe('-1')
    expect(ghost.attributes('aria-hidden')).toBe('true')
    expect(ghost.attributes('aria-label')).toBeUndefined()
    expect(ghost.attributes('role')).toBeUndefined()
  })

  it('offers no handle of its own, however long a hand rests on it', async () => {
    const ghost = await hover(mountGhost())
    expect(ghost.find('.plex__handle').exists()).toBe(false)
  })

  it('says the relation it would take, because it has nothing else to say', () => {
    expect(mountGhost().get('.plex__title-text').text()).toBe('parent')
  })

  it('asks for no menu, and lets the webview keep its own', () => {
    const ghost = mountGhost()
    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true })
    ghost.element.dispatchEvent(event)
    expect(ghost.emitted('open-menu')).toBeUndefined()
    expect(event.defaultPrevented).toBe(false)
  })
})

describe('a box with more of its title to show', () => {
  const EXPANDED_BOX = { width: 400, offset: 0 }
  const WAIT = 500

  afterEach(() => {
    vi.useRealTimers()
  })

  const mountExpandedNode = (
    expanded: ExpandedBox | null = EXPANDED_BOX,
    overrides: Partial<PlacedNode> = {},
    gestureRole: GestureRole = 'open',
    hasPills = true,
  ) => {
    vi.useFakeTimers()
    const world = stubClock()
    const node = mount(PlexNodeView, {
      props: {
        node: createNode(overrides),
        expanded,
        behavior: { ...DEFAULT_BEHAVIOR, expansionDelay: WAIT, clock: world.clock },
        gestureRole,
        hasPills,
      },
    })
    return { node, world }
  }

  /** The box width as drawn, and the position of its leading edge. */
  const getBox = (node: VueWrapper) => {
    const rect = node.get('rect')
    return {
      width: Number(rect.attributes('width')),
      x: Number(rect.attributes('x')),
    }
  }

  /** The pointer enters, rests, and the opening is drawn to its end. */
  const rest = async (view: ReturnType<typeof mountExpandedNode>) => {
    await view.node.trigger('pointerenter')
    await vi.advanceTimersByTimeAsync(WAIT)
    view.world.run()
    await view.node.vm.$nextTick()
    return view.node
  }

  it('is drawn as it was placed until the hand has been on it a while', async () => {
    const mounted = mountExpandedNode()
    await mounted.node.trigger('pointerenter')
    await vi.advanceTimersByTimeAsync(WAIT - 1)
    expect(getBox(mounted.node)).toStrictEqual({ width: 144, x: -72 })
  })

  it('widens at its current position once the hand has rested there', async () => {
    const node = await rest(mountExpandedNode())
    expect(getBox(node)).toStrictEqual({ width: 400, x: -200 })
  })

  it('carries its title and its handle out to the widened edge', async () => {
    const node = await rest(mountExpandedNode())
    const title = node.get('foreignObject')
    expect(Number(title.attributes('width'))).toBe(400)
    expect(Number(title.attributes('x'))).toBe(-200)
    expect(node.get('.plex__handle-at').attributes('transform')).toBe('translate(200 0)')
  })

  it('carries the handle of a node without a pill out beyond the widened edge', async () => {
    const node = await rest(mountExpandedNode(EXPANDED_BOX, {}, 'open', false))
    expect(node.get('.plex__handle-at').attributes('transform')).toBe(
      `translate(${200 + HANDLE_RADIUS} 0)`,
    )
  })

  it('is drawn where the widening places it', async () => {
    const node = await rest(mountExpandedNode({ width: 400, offset: -60 }))
    expect(getBox(node)).toStrictEqual({ width: 400, x: -260 })
    expect(node.get('.plex__handle-at').attributes('transform')).toBe('translate(140 0)')
  })

  it('says so as it begins to open, since only the whole picture can lift it', async () => {
    const mounted = mountExpandedNode()
    await mounted.node.trigger('pointerenter')
    await vi.advanceTimersByTimeAsync(WAIT)

    mounted.world.tick(0)
    mounted.world.tick(EXPANSION_DURATION / 2)
    await mounted.node.vm.$nextTick()
    expect(mounted.node.emitted('settle')).toStrictEqual([[true]])
  })

  it('is put back once the hand has left it', async () => {
    const mounted = mountExpandedNode()
    await rest(mounted)

    await mounted.node.trigger('pointerleave')
    mounted.world.run(1000)
    await mounted.node.vm.$nextTick()

    expect(getBox(mounted.node)).toStrictEqual({ width: 144, x: -72 })
    expect(mounted.node.emitted('settle')).toStrictEqual([[true], [false]])
  })

  it('says it is no longer open when its note is removed', async () => {
    const node = await rest(mountExpandedNode())

    const onSettle = vi.fn()
    await node.setProps({ onSettle })

    node.unmount()

    expect(onSettle).toHaveBeenCalledExactlyOnceWith(false)
  })

  it('begins the wait again where the picture moved it under the hand', async () => {
    const mounted = mountExpandedNode()
    await mounted.node.trigger('pointerenter')
    await vi.advanceTimersByTimeAsync(WAIT - 1)

    await mounted.node.setProps({ node: createNode({ x: 40 }) })
    await vi.advanceTimersByTimeAsync(WAIT - 1)
    expect(getBox(mounted.node)).toStrictEqual({ width: 144, x: -72 })

    await vi.advanceTimersByTimeAsync(1)
    mounted.world.run()
    await mounted.node.vm.$nextTick()
    expect(getBox(mounted.node)).toStrictEqual({ width: 400, x: -200 })
  })
})

describe('a box with nothing more to show', () => {
  const WAIT = 500

  afterEach(() => {
    vi.useRealTimers()
  })

  const rest = async (props: Record<string, unknown>) => {
    vi.useFakeTimers()
    const world = stubClock()
    const node = mount(PlexNodeView, {
      props: {
        node: createNode(),
        behavior: { ...DEFAULT_BEHAVIOR, expansionDelay: WAIT, clock: world.clock },
        ...props,
      },
    })
    await node.trigger('pointerenter')
    await vi.advanceTimersByTimeAsync(WAIT)
    world.run()
    await node.vm.$nextTick()
    return node
  }

  it('stays as it was placed however long the hand is on it', async () => {
    const node = await rest({ expanded: null })
    expect(Number(node.get('rect').attributes('width'))).toBe(144)
    expect(node.emitted('settle')).toBeUndefined()
  })

  it('stays as it was placed while a gesture is under way', async () => {
    const node = await rest({ expanded: { width: 400, offset: 0 }, gestureRole: 'source' })
    expect(Number(node.get('rect').attributes('width'))).toBe(144)
  })

  it('stays as it was placed while it is on its way in or out', async () => {
    const node = await rest({
      node: createNode({ opacity: 0.4 }),
      expanded: { width: 400, offset: 0 },
    })
    expect(Number(node.get('rect').attributes('width'))).toBe(144)
  })
})

describe('a node with Pill background off', () => {
  const RELATIONS: readonly PlexNodeRelation[] = [
    'focus',
    'parent',
    'child',
    'jump',
    'reference',
    'sibling',
  ]

  const mountBare = (overrides: Partial<PlacedNode> = {}, props: Record<string, unknown> = {}) =>
    mount(PlexNodeView, { props: { node: createNode(overrides), hasPills: false, ...props } })

  it('draws its title and no pill, the focus included', () => {
    for (const relation of RELATIONS) {
      const node = mountBare({ relation, title: 'Hydrology' })
      expect(node.find('.plex__box').exists(), relation).toBe(false)
      expect(node.get('.plex__title-text').text(), relation).toBe('Hydrology')
    }
  })

  it('keeps an area the size of its box that answers the pointer', () => {
    const node = mountBare({ width: 200, height: 50 })
    const areas = node
      .findAll('rect:not(.plex__box)')
      .filter(
        (rect) =>
          Number(rect.attributes('width')) === 200 && Number(rect.attributes('height')) === 50,
      )

    expect(areas.length).toBeGreaterThan(0)
  })

  it('is chosen by a press on its title', async () => {
    const node = mountBare()
    await node.get('.plex__title-text').trigger('click')
    expect(node.emitted('activate')).toHaveLength(1)
  })

  it('asks for its menu on a right-click on its title', () => {
    const node = mountBare()
    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true, button: 2 })
    node.get('.plex__title-text').element.dispatchEvent(event)
    expect(node.emitted('open-menu')).toHaveLength(1)
  })

  it('still marks the note a link would be made to, and draws its ring', () => {
    const target = mountBare({}, { gestureRole: 'target' })
    const open = mountBare({}, { gestureRole: 'open' })

    expect(target.classes()).toContain('plex__node--target')
    expect(target.findAll('rect').length).toBeGreaterThan(open.findAll('rect').length)
  })

  it('draws the dashed outline of a note about to be made', () => {
    const ghost = mountBare({ title: 'child' }, { gestureRole: 'ghost' })
    expect(ghost.find('.plex__box').exists()).toBe(true)
  })
})

describe('a node with Pill background on', () => {
  it('draws its pill, as it does when nothing is set', () => {
    for (const props of [{ hasPills: true }, {}]) {
      const node = mount(PlexNodeView, { props: { node: createNode(), ...props } })
      expect(node.find('.plex__box').exists()).toBe(true)
    }
  })
})
