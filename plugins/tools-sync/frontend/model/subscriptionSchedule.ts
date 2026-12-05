import { runInBackground } from '@numen/ui'

export interface RefreshLoopOptions {
  readonly refresh: () => Promise<void>
  readonly isWaiting: () => boolean
  readonly getWait: () => number
  readonly reportProblem: (failure: unknown) => void
}

/** Reads again after every wait, once `schedule` is called, until it stops; a read is skipped while the card waits on something else. */
export function createRefreshLoop(options: RefreshLoopOptions) {
  const { refresh, isWaiting, getWait, reportProblem } = options
  let timer: ReturnType<typeof setTimeout> | undefined
  let isStopped = false

  function schedule(): void {
    clearTimeout(timer)
    timer = undefined
    if (isStopped) return
    timer = setTimeout(() => runInBackground(tick(), reportProblem), getWait())
  }

  async function tick(): Promise<void> {
    if (!isWaiting()) await refresh()
    schedule()
  }

  function stop(): void {
    isStopped = true
    clearTimeout(timer)
  }

  return { schedule, stop }
}
