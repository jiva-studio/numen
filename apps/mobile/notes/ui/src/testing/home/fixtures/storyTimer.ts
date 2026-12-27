/**
 * The browser's timer with a way to run what waits on it at once, so a story does not wait for the pace of a stand-in.
 * What starts after that runs at its own pace again.
 */
import { nextTick } from 'vue'
import { browserTimer, type Timer } from '@numen/mobile-ui'

export function createStoryTimer() {
  const waiting = new Map<number, () => void>()

  const timer: Timer = {
    start: (run, delay) => {
      const handle = browserTimer.start(() => {
        waiting.delete(handle)
        run()
      }, delay)
      waiting.set(handle, run)
      return handle
    },
    stop: (handle) => {
      browserTimer.stop(handle)
      waiting.delete(handle)
    },
  }

  const fire = (): void => {
    const due = [...waiting]
    for (const [handle] of due) timer.stop(handle)
    for (const [, run] of due) run()
  }

  /** Runs what is waiting now and waits until the page has drawn it. */
  const runNext = async (): Promise<void> => {
    fire()
    await new Promise((resolve) => requestAnimationFrame(resolve))
  }

  /** Runs one wait after another until none is left. */
  const runAll = async (): Promise<void> => {
    while (waiting.size > 0) {
      fire()
      await nextTick()
    }
  }

  return { timer, runNext, runAll }
}

export type StoryTimer = ReturnType<typeof createStoryTimer>
