import { onScopeDispose, ref, type Ref } from 'vue'
import type { Timer } from '@/shared/api/timer'

/** How long a finger stays down before a press is a hold, in milliseconds. */
const HOLD_DELAY = 260

/** What a press of a button turns into. */
export interface HoldPressActions {
  readonly onTap: () => void
  readonly onHoldStart: () => void
  readonly onHoldEnd: (isKept: boolean) => void
}

/** The state of a press and the handlers the button wires. */
export interface HoldPress {
  readonly isHeld: Readonly<Ref<boolean>>
  readonly onPointerDown: (event: PointerEvent) => void
  readonly onPointerUp: () => void
  readonly onPointerCancel: () => void
  readonly onClick: () => void
  readonly onKeyDown: () => void
}

/**
 * Reads a press of one button as a tap or a hold. A finger lifted before the
 * delay is a tap, which arrives as the click, so a key press is a tap too. A
 * finger kept down past the delay starts a hold that lasts while it is down;
 * the browser taking the pointer away ends the hold without keeping it. The
 * click that follows a hold is no tap.
 */
export function useHoldPress(timer: Timer, actions: HoldPressActions): HoldPress {
  const isHeld = ref(false)
  let pending: number | null = null
  let isClickSpent = false

  const cancelPendingHold = (): void => {
    if (pending === null) return
    timer.stop(pending)
    pending = null
  }

  const endHold = (isKept: boolean): void => {
    isHeld.value = false
    isClickSpent = true
    actions.onHoldEnd(isKept)
  }

  const startHold = (): void => {
    pending = null
    isHeld.value = true
    actions.onHoldStart()
  }

  onScopeDispose(() => {
    cancelPendingHold()
    if (isHeld.value) endHold(false)
  })

  return {
    isHeld,
    onPointerDown: (event) => {
      if (event.button !== 0 || isHeld.value) return
      isClickSpent = false
      capturePointer(event)
      cancelPendingHold()
      pending = timer.start(startHold, HOLD_DELAY)
    },
    onPointerUp: () => {
      cancelPendingHold()
      if (isHeld.value) endHold(true)
    },
    onPointerCancel: () => {
      cancelPendingHold()
      if (isHeld.value) endHold(false)
    },
    onClick: () => {
      if (isClickSpent) {
        isClickSpent = false
        return
      }
      actions.onTap()
    },
    onKeyDown: () => {
      isClickSpent = false
    },
  }
}

function capturePointer(event: PointerEvent): void {
  const target = event.currentTarget
  if (!(target instanceof Element) || typeof target.setPointerCapture !== 'function') return
  try {
    target.setPointerCapture(event.pointerId)
  } catch (error) {
    // A pointer that is no longer active cannot be captured, and the press goes on without capture.
    if (!(error instanceof DOMException)) throw error
  }
}
