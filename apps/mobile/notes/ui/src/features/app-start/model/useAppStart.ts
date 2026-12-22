import { onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import { watchScreenShown } from '@/shared/api/screen'
import { WORDS } from '../words'

/** The text of a failure that carries no message of its own. */
const NO_MESSAGE = formatError(new Error())

/** How the app learns that the core behind what it started went away, and lets go of what it started. */
export interface CoreWatch<T> {
  /** Starts the core again when it went away, and says whether `value` no longer reaches it. */
  readonly isGone: (value: T) => Promise<boolean>
  /** Lets go of what `value` started. */
  readonly close: (value: T) => Promise<void>
}

/**
 * Runs `start` on mount and keeps what it answered. Each time the phone shows the app again it asks the core whether
 * it is still where the value reaches it: a phone that unloaded the core while the app was away gets it started again,
 * and the app is started over it with no message. Only a start that fails leaves no value and the reason, until
 * `retry` starts it again.
 */
export function useAppStart<T>(start: () => Promise<T>, watch: CoreWatch<T>) {
  const value = shallowRef<T | null>(null)
  const errorMessage = shallowRef('')
  const isStarting = shallowRef(false)
  let running: Promise<void> | null = null

  function runOnce(task: () => Promise<void>): Promise<void> {
    running ??= task().finally(() => {
      running = null
    })
    return running
  }

  function fail(why: unknown): void {
    value.value = null
    const text = formatError(why)
    errorMessage.value = text === NO_MESSAGE ? WORDS.noAnswer : text
  }

  async function startApp(): Promise<void> {
    isStarting.value = true
    try {
      value.value = await start()
      errorMessage.value = ''
    } catch (why) {
      fail(why)
    } finally {
      isStarting.value = false
    }
  }

  async function restartIfGone(): Promise<void> {
    const current = value.value
    if (current === null) return
    try {
      if (!(await watch.isGone(current))) return
    } catch (why) {
      fail(why)
      return
    }
    runInBackground(watch.close(current), reportFailure)
    await startApp()
  }

  let stopWatch = (): void => undefined
  onMounted(() => {
    stopWatch = watchScreenShown(() => runInBackground(runOnce(restartIfGone), reportFailure))
    runInBackground(runOnce(startApp), reportFailure)
  })
  onBeforeUnmount(() => stopWatch())

  return { value, errorMessage, isStarting, retry: (): Promise<void> => runOnce(startApp) }
}
