import { effectScope } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { createManualTimer } from '@/shared/fixtures/timer'
import { useHoldPress } from './useHoldPress'

const down = (clientX = 300) => new PointerEvent('pointerdown', { clientX, button: 0 })
const move = (clientX: number) => new PointerEvent('pointermove', { clientX })

const createPress = () => {
  const manual = createManualTimer()
  const actions = { onTap: vi.fn(), onHoldStart: vi.fn(), onHoldEnd: vi.fn() }
  const scope = effectScope()
  const press = scope.run(() => useHoldPress(manual.timer, actions))!
  return { manual, actions, press, scope }
}

describe('a press lifted before the delay', () => {
  it('is a tap that arrives with the click', () => {
    const { press, actions } = createPress()
    press.onPointerDown(down())
    press.onPointerUp()
    press.onClick()
    expect(actions.onTap).toHaveBeenCalledTimes(1)
    expect(actions.onHoldStart).not.toHaveBeenCalled()
  })

  it('never turns into a hold afterwards', () => {
    const { press, manual, actions } = createPress()
    press.onPointerDown(down())
    press.onPointerUp()
    expect(manual.isWaiting).toBe(false)
    expect(actions.onHoldStart).not.toHaveBeenCalled()
  })
})

describe('a press kept down past the delay', () => {
  it('keeps the hold until pointerup and ends it as kept', () => {
    const { press, manual, actions } = createPress()
    press.onPointerDown(down())
    manual.fire()
    expect(press.isHeld.value).toBe(true)
    press.onPointerUp()
    expect(actions.onHoldEnd).toHaveBeenCalledWith(true)
    expect(press.isHeld.value).toBe(false)
  })

  it('is no tap when the click after it arrives', () => {
    const { press, manual, actions } = createPress()
    press.onPointerDown(down())
    manual.fire()
    press.onPointerUp()
    press.onClick()
    expect(actions.onTap).not.toHaveBeenCalled()
  })

  it('tracks a slide to the left and cancels the hold past the cancel distance', () => {
    const { press, manual, actions } = createPress()
    press.onPointerDown(down(300))
    manual.fire()
    press.onPointerMove(move(250))
    expect(press.slide.value).toBe(-50)
    press.onPointerMove(move(170))
    expect(actions.onHoldEnd).toHaveBeenCalledWith(false)
    expect(press.slide.value).toBe(0)
    press.onPointerUp()
    expect(actions.onHoldEnd).toHaveBeenCalledTimes(1)
  })

  it('ignores a slide to the right', () => {
    const { press, manual } = createPress()
    press.onPointerDown(down(300))
    manual.fire()
    press.onPointerMove(move(400))
    expect(press.slide.value).toBe(0)
  })

  it('cancels the hold on pointercancel', () => {
    const { press, manual, actions } = createPress()
    press.onPointerDown(down())
    manual.fire()
    press.onPointerCancel()
    expect(actions.onHoldEnd).toHaveBeenCalledWith(false)
  })
})

describe('what is not a press', () => {
  it('ignores a button other than the main one', () => {
    const { press, manual } = createPress()
    press.onPointerDown(new PointerEvent('pointerdown', { button: 2 }))
    expect(manual.isWaiting).toBe(false)
  })

  it('takes a key press after a hold as a tap', () => {
    const { press, manual, actions } = createPress()
    press.onPointerDown(down())
    manual.fire()
    press.onPointerUp()
    press.onKeyDown()
    press.onClick()
    expect(actions.onTap).toHaveBeenCalledTimes(1)
  })

  it('stops the waiting timer when its scope ends', () => {
    const { press, manual, scope } = createPress()
    press.onPointerDown(down())
    scope.stop()
    expect(manual.isWaiting).toBe(false)
  })

  it('cancels an active hold when its scope ends', () => {
    const { press, manual, actions, scope } = createPress()
    press.onPointerDown(down())
    manual.fire()
    scope.stop()
    expect(actions.onHoldEnd).toHaveBeenCalledWith(false)
    expect(press.isHeld.value).toBe(false)
  })
})
