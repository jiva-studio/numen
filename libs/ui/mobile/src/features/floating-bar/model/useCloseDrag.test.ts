import { effectScope } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useCloseDrag } from './useCloseDrag'

const TRAVEL = 200

const scopes: ReturnType<typeof effectScope>[] = []
afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
})

const createEvent = (type: string, clientY: number, time: number, pointerId = 1) => {
  const event = new PointerEvent(type, { clientY, pointerId })
  Object.defineProperty(event, 'timeStamp', { value: time })
  return event
}

const createDrag = (canClose = () => true) => {
  const close = vi.fn()
  const scope = effectScope()
  scopes.push(scope)
  const drag = scope.run(() => useCloseDrag({ canClose, getTravel: () => TRAVEL, close }))!
  const press = (y: number, time: number) => drag.onPointerDown(createEvent('pointerdown', y, time))
  const send = (...details: Parameters<typeof createEvent>) =>
    window.dispatchEvent(createEvent(...details))
  return { drag, close, press, send, scope }
}

describe('a finger that drags a field', () => {
  it('moves it by the part of the way the finger went', () => {
    const { drag, press, send } = createDrag()
    press(100, 0)
    expect(drag.progress.value).toBeNull()
    send('pointermove', 150, 100)
    expect(drag.progress.value).toBe(0.25)
    drag.onPointerDown(createEvent('pointerdown', 150, 110, 2))
    send('pointermove', 160, 120)
    expect(drag.progress.value).toBe(0.3)
    send('pointermove', 900, 200)
    expect(drag.progress.value).toBe(1)
  })

  it('leaves it open when the finger moves up', () => {
    const { drag, press, send } = createDrag()
    press(100, 0)
    send('pointermove', 40, 100)
    expect(drag.progress.value).toBe(0)
  })

  it('ignores another finger', () => {
    const { drag, close, press, send } = createDrag()
    press(100, 0)
    send('pointermove', 200, 100, 2)
    send('pointerup', 200, 600, 2)
    send('pointercancel', 200, 600, 2)
    expect(drag.progress.value).toBeNull()
    expect(close).not.toHaveBeenCalled()
    send('pointermove', 200, 700)
    expect(drag.progress.value).toBe(0.5)
  })

  it('does nothing to a field that cannot close', () => {
    const { drag, close, press, send } = createDrag(() => false)
    press(100, 0)
    send('pointermove', 200, 100)
    send('pointerup', 200, 600)
    expect(drag.progress.value).toBeNull()
    expect(close).not.toHaveBeenCalled()
  })
})

describe('the end of a drag', () => {
  it.each([
    ['closes the field past the distance', [180, 1000], 180, 2000, 1],
    ['leaves it open before the distance', [120, 1000], 120, 2000, 0],
    ['closes it on a quick flick down', [105, 10], 115, 20, 1],
    ['leaves it open after a tap that slips', [103, 3], 104, 4, 0],
    ['leaves it open when the finger goes back up quickly', [220, 1000], 180, 1020, 0],
  ] as const)('%s', (_name, [moveY, moveTime], releaseY, releaseTime, closes) => {
    const { drag, close, press, send } = createDrag()
    press(100, 0)
    send('pointermove', moveY, moveTime)
    send('pointerup', releaseY, releaseTime)
    expect(close).toHaveBeenCalledTimes(closes)
    expect(drag.progress.value).toBeNull()
  })

  it('uses the point exactly one hundred milliseconds before the release', () => {
    const { press, send, close } = createDrag()
    press(100, 0)
    send('pointermove', 101, 95)
    send('pointerup', 120, 100)
    expect(close).not.toHaveBeenCalled()
  })

  it('closes on a quick flick between press and release alone', () => {
    const { press, send, close } = createDrag()
    press(100, 0)
    send('pointerup', 110, 10)
    expect(close).toHaveBeenCalledOnce()
  })

  it('leaves the field open when the system takes the touch away', () => {
    const { drag, close, press, send } = createDrag()
    press(100, 0)
    send('pointermove', 200, 100)
    send('pointercancel', 200, 200)
    send('pointermove', 240, 300)
    send('pointerup', 240, 400)
    expect(drag.progress.value).toBeNull()
    expect(close).not.toHaveBeenCalled()
    press(100, 500)
    send('pointermove', 200, 600)
    expect(drag.progress.value).toBe(0.5)
  })

  it('leaves the field open when it may no longer close', () => {
    let canClose = true
    const { close, press, send } = createDrag(() => canClose)
    press(100, 0)
    send('pointermove', 200, 100)
    canClose = false
    send('pointerup', 200, 1000)
    expect(close).not.toHaveBeenCalled()
  })

  it('is not read once the field is removed', () => {
    const { close, press, send, scope } = createDrag()
    press(100, 0)
    scope.stop()
    send('pointerup', 200, 1000)
    expect(close).not.toHaveBeenCalled()
  })
})
