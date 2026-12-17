/**
 * Keeps the cloud vaults fresh while the window is shown: a refresh when the window gets focus or
 * becomes visible, at most once a minute, and one every interval while it stays visible.
 */
import { getCurrentDate, win } from '@numen/ui'

const CLOUD_REFRESH_INTERVAL_MS = 5 * 60 * 1000
const MIN_WAKE_GAP_MS = 60 * 1000

/** What watching the window uses of the browser. */
interface CloudWatchPorts {
  readonly isVisible: () => boolean
  readonly onWake: (listener: () => void) => () => void
  readonly every: (task: () => void, ms: number) => () => void
  readonly getTime: () => number
}

const browserCloudWatchPorts: CloudWatchPorts = {
  isVisible: () => win.document.visibilityState === 'visible',
  onWake: (listener) => {
    win.addEventListener('focus', listener)
    win.document.addEventListener('visibilitychange', listener)
    return () => {
      win.removeEventListener('focus', listener)
      win.document.removeEventListener('visibilitychange', listener)
    }
  },
  every: (task, ms) => {
    const timer = setInterval(task, ms)
    return () => clearInterval(timer)
  },
  getTime: () => getCurrentDate().getTime(),
}

/**
 * Refreshes through `refresh`, which does not overlap itself; returns the stop of the watching. A wake within a minute
 * of the last refresh refreshes nothing: switching between windows reads the cloud at most once a minute.
 */
export function watchCloudVaults(
  refresh: () => void,
  ports: CloudWatchPorts = browserCloudWatchPorts,
): () => void {
  let stopTimer: (() => void) | undefined
  let refreshedAt = Number.NEGATIVE_INFINITY

  const refreshNow = (): void => {
    refreshedAt = ports.getTime()
    refresh()
  }
  const startTimer = (): void => {
    stopTimer ??= ports.every(refreshNow, CLOUD_REFRESH_INTERVAL_MS)
  }
  const endTimer = (): void => {
    stopTimer?.()
    stopTimer = undefined
  }
  const wake = (): void => {
    if (!ports.isVisible()) return endTimer()
    startTimer()
    if (ports.getTime() - refreshedAt >= MIN_WAKE_GAP_MS) refreshNow()
  }

  if (ports.isVisible()) startTimer()
  const stopWake = ports.onWake(wake)
  return () => {
    stopWake()
    endTimer()
  }
}
