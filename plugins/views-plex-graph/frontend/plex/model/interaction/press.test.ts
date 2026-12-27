/**
 * What a press on a node evaluates to: when the node takes a gesture, and what the
 * keyboard does with the keys it answers.
 */
import { describe, expect, it, vi } from 'vitest'
import { useNodePress, type NodePressProps, type NodePressReport } from './press'
import { byDoubleClick } from './destination'
import type { ReachStrategy } from './reachStrategy'
import type { GestureRole, PlacedNode, Position } from '../../../lib/layout/node'

const NODE: PlacedNode = {
  id: 'one',
  title: 'A node',
  relation: 'child',
  x: 0,
  y: 0,
  width: 144,
  height: 36,
  order: 0,
  opacity: 1,
}

function createPress(
  gestureRole: GestureRole = 'open',
  middle: Position | null = { x: 5, y: 7 },
  node: Partial<PlacedNode> = {},
) {
  const response = {
    activate: vi.fn<NodePressReport['activate']>(),
    show: vi.fn<NodePressReport['show']>(),
    reach: vi.fn<NodePressReport['reach']>(),
    openMenu: vi.fn<NodePressReport['openMenu']>(),
  }
  let site!: Parameters<ReachStrategy['listeners']>[0]
  const reaching: ReachStrategy = {
    hasHandle: false,
    listeners: (provided) => {
      site = provided
      return {}
    },
  }
  const props: NodePressProps = {
    node: { ...NODE, ...node },
    gestureRole,
    behavior: { reaching, showing: byDoubleClick },
  }
  const press = useNodePress(props, () => middle, response)
  return { press, response: response, site }
}

const key = (name: string, overrides: KeyboardEventInit = {}) =>
  new KeyboardEvent('keydown', { key: name, cancelable: true, ...overrides })

describe('a node that takes a gesture', () => {
  it('is ready where it is open', () => {
    expect(createPress('open').site.ready()).toBe(true)
  })

  it.each<GestureRole>(['closed', 'source', 'target'])('is not ready where it is %s', (role) => {
    expect(createPress(role).site.ready()).toBe(false)
  })

  it('is not ready where it is not a node yet', () => {
    expect(createPress('ghost').site.ready()).toBe(false)
  })

  it('passes the press that began the gesture on', () => {
    const { site, response } = createPress()
    const event = new PointerEvent('pointerdown')
    site.reach(event)
    expect(response.reach).toHaveBeenCalledWith(event)
  })
})

describe('the state of a node', () => {
  const states: {
    name: string
    gestureRole: GestureRole
    node: Partial<PlacedNode>
    canReach: boolean
    canStop: boolean
    isAnnounced: boolean
  }[] = [
    {
      name: 'a related note',
      gestureRole: 'open',
      node: {},
      canReach: true,
      canStop: true,
      isAnnounced: true,
    },
    {
      name: 'the focus',
      gestureRole: 'open',
      node: { relation: 'focus' },
      canReach: false,
      canStop: true,
      isAnnounced: true,
    },
    {
      name: 'a node on its way in or out',
      gestureRole: 'open',
      node: { opacity: 0.4 },
      canReach: false,
      canStop: false,
      isAnnounced: false,
    },
    {
      name: 'a node that is not there yet',
      gestureRole: 'ghost',
      node: {},
      canReach: false,
      canStop: false,
      isAnnounced: false,
    },
  ]

  it.each(states)(
    'of $name: chosen $canReach, opened $canStop, announced $isAnnounced',
    ({ gestureRole, node, canReach, canStop, isAnnounced }) => {
      const { press, response } = createPress(gestureRole, null, node)

      press.handlers.onClick()
      press.handlers.onKeyDown(key('Enter'))
      press.handlers.onDoubleClick(new MouseEvent('dblclick'))
      press.handlers.onKeyDown(key('Enter', { shiftKey: true }))

      expect(response.activate).toHaveBeenCalledTimes(canReach ? 2 : 0)
      expect(response.show).toHaveBeenCalledTimes(canStop ? 2 : 0)
      expect(press.role.canReach.value).toBe(canReach)
      expect(press.role.canStop.value).toBe(canStop)
      expect(press.role.isAnnounced.value).toBe(isAnnounced)
    },
  )
})

describe('a double click', () => {
  it('opens the node here, and in a split with Alt', () => {
    const { press, response } = createPress()

    press.handlers.onDoubleClick(new MouseEvent('dblclick'))
    press.handlers.onDoubleClick(new MouseEvent('dblclick', { altKey: true }))

    expect(response.show.mock.calls).toStrictEqual([['current'], ['split']])
  })
})

describe('the menu key', () => {
  it('opens the menu at the middle of the node and keeps the browser from acting on it', () => {
    const { press, response } = createPress()
    const event = key('ContextMenu')
    press.handlers.onKeyDown(event)
    expect(response.openMenu).toHaveBeenCalledWith({ x: 5, y: 7 }, 'keyboard')
    expect(event.defaultPrevented).toBe(true)
  })

  it('opens nothing where the node has no middle to open at', () => {
    const { press, response } = createPress('open', null)
    const event = key('ContextMenu')
    press.handlers.onKeyDown(event)
    expect(response.openMenu).not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(true)
  })

  it('is left alone by a node that is not there yet', () => {
    const { press, response } = createPress('ghost')
    const event = key('ContextMenu')
    press.handlers.onKeyDown(event)
    expect(response.openMenu).not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(false)
  })
})

describe('the keys that choose and show', () => {
  it.each(['Enter', ' '])(
    'opens the node on Shift and the key "%s", and keeps the browser from acting',
    (name) => {
      const { press, response } = createPress()
      const event = key(name, { shiftKey: true })
      press.handlers.onKeyDown(event)
      expect(response.show).toHaveBeenCalledWith('current')
      expect(response.activate).not.toHaveBeenCalled()
      expect(event.defaultPrevented).toBe(true)
    },
  )

  it('asks for it alongside the reader with Alt retained', () => {
    const { press, response } = createPress()
    press.handlers.onKeyDown(key('Enter', { shiftKey: true, altKey: true }))
    expect(response.show).toHaveBeenCalledWith('split')
  })

  it('chooses the node on Enter, and keeps the browser from acting', () => {
    const { press, response } = createPress()
    const event = key('Enter')
    press.handlers.onKeyDown(event)
    expect(response.activate).toHaveBeenCalledTimes(1)
    expect(response.show).not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(true)
  })

  it.each(['a', 'ArrowDown'])('leaves the key %s to the browser', (name) => {
    const { press, response } = createPress()
    const event = key(name)
    press.handlers.onKeyDown(event)
    expect(response.activate).not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(false)
  })
})
