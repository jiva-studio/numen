import { describe, expect, it } from 'vitest'
import { useToastDrag } from './useToastDrag'

function createDrag() {
  const drag = useToastDrag()
  const point = (type: string, dx: number, dy: number) =>
    new PointerEvent(type, { clientX: 200 + dx, clientY: 80 + dy })
  return {
    drag,
    press: () => drag.on.onDown(point('pointerdown', 0, 0)),
    move: (dx: number, dy: number) => drag.on.onMove(point('pointermove', dx, dy)),
    release: (dx: number, dy: number) => drag.on.onUp(point('pointerup', dx, dy)),
    cancel: drag.on.onCancel,
  }
}

const REST = { translate: '0 0px', '--toast-away': '0 -250%' }

describe('the drag of an alert toast', () => {
  it('waits for a direction before following a finger', () => {
    const { drag, press, move } = createDrag()
    expect(drag.isDragged.value).toBe(false)
    expect(drag.style.value).toEqual(REST)
    press()
    move(2, -3)
    expect(drag.isDragged.value).toBe(false)
    expect(drag.style.value).toEqual(REST)
    move(3, -12)
    expect(drag.isDragged.value).toBe(true)
    expect(drag.style.value).toEqual({ translate: '0 -12px', '--toast-away': '0 -250%' })
  })

  it('keeps the first direction as the finger changes course', () => {
    const { drag, press, move, release } = createDrag()
    press()
    move(-12, 2)
    expect(drag.style.value).toEqual({ translate: '-12px 0', '--toast-away': '-110% 0' })
    move(0, -40)
    expect(drag.style.value).toEqual({ translate: '0px 0', '--toast-away': '110% 0' })
    release(75, -80)
    expect(drag.isAway.value).toBe(true)
    expect(drag.isDragged.value).toBe(false)
    expect(drag.style.value).toEqual({ translate: '75px 0', '--toast-away': '110% 0' })
  })

  it('returns to its place after a short drag', () => {
    const { drag, press, move, release } = createDrag()
    press()
    move(0, -30)
    release(0, -20)
    expect(drag.isAway.value).toBe(false)
    expect(drag.isDragged.value).toBe(false)
    expect(drag.style.value).toEqual(REST)
  })

  it('keeps the final offset of an upward swipe during dismissal', () => {
    const { drag, press, release } = createDrag()
    press()
    release(5, -40)
    expect(drag.isAway.value).toBe(true)
    expect(drag.isDragged.value).toBe(false)
    expect(drag.style.value).toEqual({ translate: '0 -40px', '--toast-away': '0 -250%' })
  })

  it('ends the drag on cancellation and ignores the rest of that touch', () => {
    const { drag, press, move, cancel, release } = createDrag()
    press()
    move(-90, 0)
    cancel()
    expect(drag.isDragged.value).toBe(false)
    expect(drag.style.value).toEqual(REST)
    move(-100, 0)
    release(-100, 0)
    expect(drag.isAway.value).toBe(false)
    expect(drag.style.value).toEqual(REST)
  })

  it('starts a new press from rest even if the last drag was sideways', () => {
    const { drag, press, move } = createDrag()
    press()
    move(40, 0)
    press()
    expect(drag.isDragged.value).toBe(false)
    expect(drag.style.value).toEqual(REST)
    move(2, -12)
    expect(drag.style.value).toEqual({ translate: '0 -12px', '--toast-away': '0 -250%' })
  })
})
