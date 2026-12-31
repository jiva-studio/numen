import type { Timer } from '@numen/mobile-ui'

/** A timer whose `pending` runs wait for `fire`. */
export function createManualTimer() {
  const pending = new Map<number, () => void>()
  let last = 0
  const timer: Timer = {
    start: (run) => {
      last += 1
      pending.set(last, run)
      return last
    },
    stop: (handle) => {
      pending.delete(handle)
    },
  }
  const fire = (): void => {
    const runs = [...pending.values()]
    pending.clear()
    runs.forEach((run) => run())
  }
  return { timer, pending, fire }
}
