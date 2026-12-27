import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import type { Clock } from '@numen/ui'
import { moveSlotRow, type SlotRow } from '../lib/slotLayout'
import type { SlotGroup } from '../types'
import { useSlotDrag } from './useSlotDrag'

const group: SlotGroup = { slot: 'titleBar.commands', title: 'Actions', contributors: [] }
const PITCH = 28

const entry = (key: string): SlotRow => ({
  kind: 'entry',
  key,
  label: key,
  pluginName: 'Alpha',
  isHidden: false,
})
const separator = (n: number): SlotRow => ({ kind: 'separator', key: `separator:${n}` })

function createClock() {
  let queue: ((now: number) => void)[] = []
  const clock: Clock = {
    now: () => 0,
    schedule: (run) => queue.push(run),
    cancel: vi.fn(),
  }
  const frame = (): void => {
    const run = queue
    queue = []
    run.forEach((one) => one(0))
  }
  return { clock, frame }
}

function createList(count: number) {
  const list = document.createElement('ul')
  const rows = Array.from({ length: count }, (_, at) => {
    const row = document.createElement('li')
    const grip = document.createElement('button')
    row.append(grip)
    row.getBoundingClientRect = () => new DOMRect(0, at * PITCH, 100, PITCH)
    list.append(row)
    return { row, grip }
  })
  document.body.append(list)
  return { list, rows }
}

function setup(initial: readonly SlotRow[], getMoved: typeof moveSlotRow = moveSlotRow) {
  const { clock, frame } = createClock()
  let rows = initial
  const moves: (readonly [from: number, to: number])[] = []
  const { list, rows: dom } = createList(initial.length)
  const scope = effectScope()
  const drag = scope.run(() =>
    useSlotDrag(
      {
        getRows: () => rows,
        move: (_group, from, to) => {
          moves.push([from, to])
          rows = getMoved(rows, from, to)
          return rows
        },
      },
      clock,
    ),
  )!

  const pointer = (type: string, y: number, pointerId = 1): void => {
    window.dispatchEvent(new PointerEvent(type, { clientY: y, pointerId, bubbles: true }))
  }
  const press = (at: number, y: number, button = 0): void => {
    const grip = dom[at]!.grip
    grip.addEventListener('pointerdown', (event) => drag.onGripPress(group, at, event), {
      once: true,
    })
    grip.dispatchEvent(
      new PointerEvent('pointerdown', { clientY: y, pointerId: 1, button, bubbles: true }),
    )
  }
  const transition = (on: 'Run' | 'End', key: string): void => {
    const row = dom[0]!.row
    const event = { target: row, currentTarget: row, propertyName: 'transform' }
    drag[`onRowTransition${on}`](event as unknown as TransitionEvent, key)
  }
  const isLifted = (key: string, at: number): boolean =>
    drag.getRowClass(group, key)['plugin-slots__row--lifted'] === true && at >= 0

  return {
    drag,
    dom,
    frame,
    pointer,
    press,
    transitionRun: (key: string) => transition('Run', key),
    transitionEnd: (key: string) => transition('End', key),
    isLifted,
    getRows: () => rows,
    changeRows: (next: readonly SlotRow[]): void => {
      rows = next
    },
    moves,
    list,
    scope,
  }
}

afterEach(() => {
  document.body.replaceChildren()
})

const dropOneRowDown = (page: ReturnType<typeof setup>): void => {
  page.press(0, 14)
  page.pointer('pointermove', 30)
  page.pointer('pointermove', 44)
  page.pointer('pointerup', 44)
}

const ROWS = [entry('a'), entry('b'), entry('c')]

const liftFirstRow = (page: ReturnType<typeof setup>): void => {
  page.press(0, 14)
  page.pointer('pointermove', 30)
  page.pointer('pointermove', 44)
  expect(page.isLifted('a', 0)).toBe(true)
}

const isSettling = (page: ReturnType<typeof setup>, key: string): boolean =>
  page.drag.getRowClass(group, key)['plugin-slots__row--settling'] === true

describe('the row dropped in a slot', () => {
  it('clears settling on the third frame where no transition runs', () => {
    const page = setup([entry('a'), entry('b'), entry('c')])
    dropOneRowDown(page)
    page.frame()
    page.frame()
    expect(page.isLifted('a', 1)).toBe(false)
    expect(isSettling(page, 'a')).toBe(true)
    page.frame()

    expect(isSettling(page, 'a')).toBe(false)
    expect(page.drag.getRowStyle(group, 'a', 1)).toBeUndefined()
    page.scope.stop()
  })

  it('clears settling when the offset to the landing is zero', () => {
    const page = setup([entry('a'), entry('b'), entry('c')])
    page.press(0, 14)
    page.pointer('pointermove', 30)
    page.pointer('pointermove', 14)
    page.pointer('pointerup', 14)

    expect(page.isLifted('a', 0)).toBe(true)
    page.frame()
    page.frame()
    page.frame()

    expect(page.isLifted('a', 0)).toBe(false)
    expect(isSettling(page, 'a')).toBe(false)
    page.scope.stop()
  })

  it('stays until its own transition ends where motion runs', () => {
    const page = setup([entry('a'), entry('b'), entry('c')])
    dropOneRowDown(page)
    page.frame()
    page.frame()
    page.transitionRun('a')
    page.frame()

    expect(isSettling(page, 'a')).toBe(true)
    page.transitionEnd('a')
    expect(isSettling(page, 'a')).toBe(false)
    page.scope.stop()
  })

  it('keeps settling when the transition of another row ends', () => {
    const page = setup([entry('a'), entry('b'), entry('c')])
    dropOneRowDown(page)
    page.frame()
    page.frame()
    page.transitionRun('a')
    page.transitionEnd('b')

    expect(isSettling(page, 'a')).toBe(true)
    page.scope.stop()
  })
})

describe('a row dropped two places down', () => {
  const dropTwoRowsDown = (page: ReturnType<typeof setup>): void => {
    page.press(0, 14)
    page.pointer('pointermove', 30)
    page.pointer('pointermove', 70)
    page.pointer('pointerup', 70)
  }

  it('leaves no slot marked and no row lifted after it settles', () => {
    const page = setup(ROWS)
    dropTwoRowsDown(page)
    expect(page.moves).toStrictEqual([[0, 2]])

    page.frame()
    page.frame()

    expect(page.isLifted('a', 2)).toBe(false)
    expect(page.drag.isPressed(group)).toBe(false)
    page.scope.stop()
  })

  it('settles from where it was dropped when the rows keep it at the first place', () => {
    const page = setup(ROWS, (rows) => rows)

    dropTwoRowsDown(page)

    expect(page.drag.getRowStyle(group, 'a', 0)).toStrictEqual({
      transform: `translate3d(0, ${2 * PITCH}px, 0)`,
    })
    page.scope.stop()
  })

  it('settles at the place it was dropped at when the rows no longer hold it', () => {
    const page = setup(ROWS, (rows) => rows.slice(1))

    dropTwoRowsDown(page)

    expect(page.drag.getRowStyle(group, 'a', 2)).toBeUndefined()
    page.scope.stop()
  })
})

describe('a separator dragged past another', () => {
  it('lands the row that keeps its key at the place the rows give it, not where it was dropped', () => {
    const page = setup([separator(0), entry('x'), separator(1)])
    page.press(2, 70)
    page.pointer('pointermove', 50)
    page.pointer('pointermove', 10)
    page.pointer('pointerup', 10)

    expect(page.getRows().map((one) => one.key)).toStrictEqual(['separator:0', 'separator:1', 'x'])
    expect(page.drag.getRowStyle(group, 'separator:1', 1)).toStrictEqual({
      transform: `translate3d(0, ${-PITCH}px, 0)`,
    })
    page.scope.stop()
  })
})

describe('a drag of a row of a slot that is abandoned', () => {
  it('commits nothing when Escape is pressed', () => {
    const page = setup([entry('a'), entry('b'), entry('c')])
    page.press(0, 14)
    page.pointer('pointermove', 30)
    page.pointer('pointermove', 60)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    page.pointer('pointerup', 60)

    expect(page.getRows().map((one) => one.key)).toStrictEqual(['a', 'b', 'c'])
    page.scope.stop()
  })

  it('puts the row back when the pointer is cancelled, and marks no slot on the next frame', () => {
    const page = setup(ROWS)
    liftFirstRow(page)

    page.pointer('pointercancel', 44)
    expect(page.isLifted('a', 0)).toBe(false)
    page.frame()

    expect(page.drag.isPressed(group)).toBe(false)
    expect(page.moves).toStrictEqual([])
    page.scope.stop()
  })

  it.each([
    ['a row is removed', [entry('a'), entry('c')]],
    ['another row takes a place', [entry('a'), entry('z'), entry('c')]],
    ['a row is added', [...ROWS, entry('d')]],
  ])('ends before the release when %s under the pointer', (_change, rows) => {
    const page = setup(ROWS)
    liftFirstRow(page)

    page.changeRows(rows)
    page.pointer('pointermove', 46)
    expect(page.isLifted('a', 0)).toBe(false)
    page.frame()
    expect(page.drag.isPressed(group)).toBe(false)

    page.pointer('pointerup', 46)
    expect(page.moves).toStrictEqual([])
    page.scope.stop()
  })

  it('commits nothing when the rows change right before the release', () => {
    const page = setup(ROWS)
    liftFirstRow(page)

    page.changeRows([entry('a'), entry('b'), entry('w')])
    page.pointer('pointerup', 44)

    expect(page.moves).toStrictEqual([])
    page.scope.stop()
  })
})

describe('a press on a grip', () => {
  it('marks its own slot, and lifts the row only once the pointer moves', () => {
    const otherGroup: SlotGroup = { slot: 'other.slot', title: 'Other', contributors: [] }
    const page = setup(ROWS)
    expect(page.drag.isPressed(group)).toBe(false)

    page.press(0, 14)
    expect(page.drag.isPressed(group)).toBe(true)
    expect(page.drag.isPressed(otherGroup)).toBe(false)
    expect(page.isLifted('a', 0)).toBe(false)

    page.pointer('pointermove', 30)
    page.pointer('pointermove', 44)
    expect(page.isLifted('a', 0)).toBe(true)
    expect(page.drag.isPressed(group)).toBe(true)
    page.scope.stop()
  })

  it('does nothing with another button than the primary one', () => {
    const page = setup(ROWS)

    page.press(0, 14, 2)

    expect(page.drag.isPressed(group)).toBe(false)
    page.scope.stop()
  })

  it('leaves the row at its place when the grip is in no list', () => {
    const page = setup(ROWS)

    page.drag.onGripPress(group, 0, new PointerEvent('pointerdown', { clientY: 14, pointerId: 1 }))
    page.pointer('pointermove', 30)
    page.pointer('pointermove', 44)
    page.pointer('pointerup', 44)

    expect(page.moves).toStrictEqual([[0, 0]])
    page.scope.stop()
  })

  it('lifts no row of the slot for a place past its rows', () => {
    const page = setup(ROWS)

    page.drag.onGripPress(group, 99, new PointerEvent('pointerdown', { clientY: 14, pointerId: 1 }))
    page.pointer('pointermove', 30)

    expect(ROWS.filter((one, at) => page.isLifted(one.key, at))).toStrictEqual([])
    page.scope.stop()
  })
})
