import { effectScope } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createManualTimer } from '@/shared/fixtures/timer'
import { useHoldPress } from './useHoldPress'

const scopes: ReturnType<typeof effectScope>[] = []

const createPress = () => {
  const manual = createManualTimer()
  const actions = {
    canHold: vi.fn(() => true),
    onTap: vi.fn(),
    onHoldStart: vi.fn(),
    onHoldEnd: vi.fn(),
  }
  const scope = effectScope()
  scopes.push(scope)
  const press = scope.run(() => useHoldPress(manual.timer, actions))!
  const pressDown = (pointerId = 1, button = 0) =>
    press.onPointerDown(new PointerEvent('pointerdown', { pointerId, button }))
  const click = (detail = 1) => press.onClick(new MouseEvent('click', { detail }))
  return { manual, actions, scope, pressDown, click }
}

const endPointer = (type: 'pointerup' | 'pointercancel', pointerId = 1) =>
  document.body.dispatchEvent(new PointerEvent(type, { pointerId, bubbles: true }))

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
})

describe('a press lifted before the delay', () => {
  it('takes a first click as a tap even without a pointer press', () => {
    const { actions, click } = createPress()
    click()
    expect(actions.onTap).toHaveBeenCalledOnce()
  })

  it('is a tap that arrives with the click', () => {
    const { manual, actions, pressDown, click } = createPress()
    pressDown()
    endPointer('pointerup')
    click()
    manual.fire()
    expect(actions.onTap).toHaveBeenCalledOnce()
    expect(actions.onHoldStart).not.toHaveBeenCalled()
    expect(actions.onHoldEnd).not.toHaveBeenCalled()
  })

  it('never turns into a hold once the system took the pointer away', () => {
    const { manual, actions, pressDown } = createPress()
    pressDown()
    endPointer('pointercancel')
    manual.fire()
    expect(actions.onHoldStart).not.toHaveBeenCalled()
  })

  it('never turns into a hold when a second finger went down before it', () => {
    const { manual, actions, pressDown } = createPress()
    pressDown(1)
    pressDown(2)
    endPointer('pointerup', 2)
    manual.fire()
    expect(actions.onHoldStart).not.toHaveBeenCalled()
  })
})

describe('a press kept down past the delay', () => {
  it('waits 260 milliseconds', () => {
    vi.useFakeTimers()
    const onHoldStart = vi.fn()
    const scope = effectScope()
    scopes.push(scope)
    const timer = {
      start: (run: () => void, delay: number) => Number(setTimeout(run, delay)),
      stop: (handle: number) => clearTimeout(handle),
    }
    const press = scope.run(() =>
      useHoldPress(timer, { canHold: () => true, onTap: vi.fn(), onHoldStart, onHoldEnd: vi.fn() }),
    )!
    press.onPointerDown(new PointerEvent('pointerdown', { button: 0 }))
    vi.advanceTimersByTime(259)
    expect(onHoldStart).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(onHoldStart).toHaveBeenCalledOnce()
    vi.useRealTimers()
  })

  it.each(['pointerup', 'pointercancel'] as const)('is a hold that ends once on %s', (type) => {
    const { manual, actions, pressDown } = createPress()
    pressDown()
    manual.fire()
    expect(actions.onHoldStart).toHaveBeenCalledOnce()
    expect(actions.onHoldEnd).not.toHaveBeenCalled()
    endPointer(type)
    endPointer(type)
    expect(actions.onHoldEnd).toHaveBeenCalledOnce()
  })

  it.each(['pointerup', 'pointercancel'] as const)(
    'ends on %s even when the button stops bubbling',
    (type) => {
      const { manual, actions, pressDown } = createPress()
      const button = document.body.appendChild(document.createElement('button'))
      button.addEventListener(type, (event) => event.stopPropagation())
      pressDown()
      manual.fire()
      button.dispatchEvent(new PointerEvent(type, { pointerId: 1, bubbles: true }))
      button.remove()
      expect(actions.onHoldEnd).toHaveBeenCalledOnce()
    },
  )

  it('goes on when another finger is lifted', () => {
    const { manual, actions, pressDown } = createPress()
    pressDown(1)
    manual.fire()
    endPointer('pointerup', 2)
    expect(actions.onHoldEnd).not.toHaveBeenCalled()
    endPointer('pointerup', 1)
    expect(actions.onHoldEnd).toHaveBeenCalledOnce()
  })

  it('is no tap when the click after it arrives, and the next click is one', () => {
    const { manual, actions, pressDown, click } = createPress()
    pressDown()
    manual.fire()
    endPointer('pointerup')
    click()
    expect(actions.onTap).not.toHaveBeenCalled()
    click()
    expect(actions.onTap).toHaveBeenCalledOnce()
  })
})

describe('a tap after a hold that no click followed', () => {
  const createEndedHold = () => {
    const created = createPress()
    created.pressDown()
    created.manual.fire()
    endPointer('pointercancel')
    return created
  }

  it('counts when a finger makes it, also where a hold is not allowed', () => {
    const { actions, pressDown, click } = createEndedHold()
    actions.canHold.mockReturnValue(false)
    pressDown()
    endPointer('pointerup')
    click()
    expect(actions.onTap).toHaveBeenCalledOnce()
  })

  it('counts when a key or a screen reader makes it', () => {
    const { actions, click } = createEndedHold()
    click(0)
    expect(actions.onTap).toHaveBeenCalledOnce()
  })
})

describe('what is no hold', () => {
  it('is a press of a button other than the main one', () => {
    const { manual, pressDown } = createPress()
    pressDown(1, 2)
    expect(manual.isWaiting).toBe(false)
  })

  it('is a press where a hold is not allowed, and it stays a tap', () => {
    const { manual, actions, pressDown, click } = createPress()
    actions.canHold.mockReturnValue(false)
    pressDown()
    expect(manual.isWaiting).toBe(false)
    endPointer('pointerup')
    click()
    expect(actions.onTap).toHaveBeenCalledOnce()
  })

  it('is a press where a hold stops being allowed before the delay ends', () => {
    const { manual, actions, pressDown, click } = createPress()
    pressDown()
    actions.canHold.mockReturnValue(false)
    manual.fire()
    endPointer('pointerup')
    click()
    expect(actions.onHoldStart).not.toHaveBeenCalled()
    expect(actions.onHoldEnd).not.toHaveBeenCalled()
    expect(actions.onTap).toHaveBeenCalledOnce()
  })
})

describe('a press whose scope ends', () => {
  it('starts no hold', () => {
    const { manual, scope, pressDown } = createPress()
    pressDown()
    scope.stop()
    expect(manual.isWaiting).toBe(false)
  })

  it('reports nothing more of a hold', () => {
    const { manual, actions, scope, pressDown } = createPress()
    pressDown()
    manual.fire()
    scope.stop()
    endPointer('pointerup')
    expect(actions.onHoldEnd).not.toHaveBeenCalled()
  })
})
