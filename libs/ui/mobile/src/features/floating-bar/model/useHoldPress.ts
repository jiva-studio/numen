import { onScopeDispose } from 'vue'
import { win } from '@numen/ui'
import type { Timer } from '@/shared/api/timer'

/** How long a finger stays down before a press is a hold, in milliseconds. */
const HOLD_DELAY = 260

/** What a press of a button turns into. `canHold` is false where a press has only a tap. */
export interface HoldPressActions {
  readonly canHold: () => boolean
  readonly onTap: () => void
  readonly onHoldStart: () => void
  readonly onHoldEnd: () => void
}

/** The handlers a button wires. */
export interface HoldPress {
  readonly onPointerDown: (event: PointerEvent) => void
  readonly onClick: (event: MouseEvent) => void
}

/**
 * Reads a press of one button as a tap or a hold. A finger lifted before the
 * delay is a tap, which arrives as the click, so a key press is a tap too. A
 * finger kept down past the delay starts a hold, which ends when the finger is
 * lifted or the system takes the touch away. The end is read from the window,
 * so the button may go away during the hold. The click that follows a hold is
 * no tap. A hold whose scope ends is not reported as ended.
 */
export function useHoldPress(timer: Timer, actions: HoldPressActions): HoldPress {
  let pointerId: number | null = null
  let pending: number | null = null
  let isHeld = false
  let isClickSpent = false

  const forgetPress = (): void => {
    if (pending !== null) timer.stop(pending)
    pointerId = null
    pending = null
    isHeld = false
    win.removeEventListener('pointerup', onPointerEnd, true)
    win.removeEventListener('pointercancel', onPointerEnd, true)
  }

  const startHold = (): void => {
    pending = null
    if (!actions.canHold()) return
    isHeld = true
    actions.onHoldStart()
  }

  function onPointerEnd(event: PointerEvent): void {
    if (event.pointerId !== pointerId) return
    isClickSpent = isHeld
    forgetPress()
    if (isClickSpent) actions.onHoldEnd()
  }

  onScopeDispose(forgetPress)

  return {
    onPointerDown: (event) => {
      if (event.button !== 0) return
      isClickSpent = false
      if (!actions.canHold()) return
      forgetPress()
      pointerId = event.pointerId
      pending = timer.start(startHold, HOLD_DELAY)
      win.addEventListener('pointerup', onPointerEnd, true)
      win.addEventListener('pointercancel', onPointerEnd, true)
    },
    onClick: (event) => {
      // A click made by a key or a screen reader has no detail, and it never ends a hold.
      const isAfterHold = isClickSpent && event.detail !== 0
      isClickSpent = false
      if (!isAfterHold) actions.onTap()
    },
  }
}
