/** A clock that moves only when a test moves it. */
import type { Clock } from '@numen/ui'

const FRAME = 20

export function createManualClock() {
  let time = 0
  let handles = 0
  let waiting: (() => void) | null = null

  const clock: Clock = {
    now: () => time,
    schedule: (run) => {
      waiting = () => run(time)
      handles += 1
      return handles
    },
    cancel: () => {
      waiting = null
    },
  }

  return {
    clock,
    get isWaiting() {
      return waiting !== null
    },
    /** Moves the time on and runs the frames due in it. */
    advance(duration: number) {
      for (const end = time + duration; time < end;) {
        time += FRAME
        const run = waiting
        waiting = null
        run?.()
      }
    },
  }
}
