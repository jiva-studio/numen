/** How many runs in a row may fail before the poller gives up. */
const MAX_FAILURES = 5

type TimerHandle = ReturnType<typeof setTimeout>

/** What a poller waits with; a test passes a timer of its own. */
export interface Timer {
  set(run: () => void, delayMs: number): TimerHandle
  clear(handle: TimerHandle): void
}

/** The timer of the platform. */
export const GLOBAL_TIMER: Timer = {
  set: (run, delayMs) => setTimeout(run, delayMs),
  clear: (handle) => clearTimeout(handle),
}

export interface PollerOptions {
  readonly timer: Timer
  /** The wait before a run; a function is read at each wait. */
  readonly delayMs: number | (() => number)
  /** Receives the failure of a run. */
  readonly onFail: (failure: unknown) => void
  /** The time after `start` at which the poller stops by itself, and what then happens. */
  readonly limit?: { readonly afterMs: number; readonly onReached: () => void }
}

/**
 * Runs a task again after a delay until it is stopped; the next run is set by the task itself. A task that
 * reports its failures with `countFailure` is not run again once `MAX_FAILURES` of them came in a row.
 */
export function createPoller(options: PollerOptions) {
  const { timer, delayMs, onFail, limit } = options
  let pending: TimerHandle | undefined
  let limitTimer: TimerHandle | undefined
  let isStopped = false
  let failures = 0
  const stop = (): void => {
    isStopped = true
    if (pending !== undefined) timer.clear(pending)
    if (limitTimer !== undefined) timer.clear(limitTimer)
    pending = undefined
    limitTimer = undefined
  }
  const runAgain = (task: () => Promise<unknown>): void => {
    if (isStopped) return
    if (pending !== undefined) timer.clear(pending)
    pending = timer.set(
      () => {
        task().catch(onFail)
      },
      typeof delayMs === 'function' ? delayMs() : delayMs,
    )
  }
  /** Runs the task after the first wait, or at once, and starts the limit; a stopped poller starts again. */
  const start = (task: () => Promise<unknown>, isImmediate = false): void => {
    isStopped = false
    failures = 0
    if (limitTimer !== undefined) timer.clear(limitTimer)
    if (limit !== undefined) {
      limitTimer = timer.set(() => {
        stop()
        limit.onReached()
      }, limit.afterMs)
    }
    if (isImmediate) task().catch(onFail)
    else runAgain(task)
  }
  const countFailure = (): boolean => {
    failures += 1
    if (failures < MAX_FAILURES) return false
    stop()
    return true
  }
  const countSuccess = (): void => {
    failures = 0
  }
  return { start, stop, runAgain, countFailure, countSuccess }
}
