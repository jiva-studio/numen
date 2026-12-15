import { ref } from 'vue'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import { readWords } from '../lib/readWords'
import { WORDS } from '../words'

/** How long the phone waits between two reads of the identity while a restore completes. */
const READ_INTERVAL_MS = 1000

/** How long the phone waits for the restore to complete before it says the server has not answered. */
const READ_LIMIT_MS = 60_000

/** The number of recovery words. */
const WORD_COUNT = 12

const waitFor = (ms: number, signal: AbortSignal): Promise<void> =>
  new Promise((resolve, reject) => {
    const timer = setTimeout(resolve, ms)
    signal.addEventListener(
      'abort',
      () => {
        clearTimeout(timer)
        reject(signal.reason)
      },
      { once: true },
    )
  })

/**
 * The restore of the identity of another device from its 12 recovery words: the words go to the core, and the phone
 * reads the identity a second apart, for a minute at most, until the sync server completed the restore. The words are
 * forgotten once the identity is restored or the person cancels.
 */
export function useIdentityRestore(
  api: IdentityApi,
  wait: (ms: number, signal: AbortSignal) => Promise<void> = waitFor,
) {
  const text = ref('')
  const problem = ref('')
  const isBusy = ref(false)
  let restoring: AbortController | undefined

  async function readRestoredIdentity(signal: AbortSignal): Promise<PhoneIdentity | undefined> {
    for (let waited = 0; waited < READ_LIMIT_MS; waited += READ_INTERVAL_MS) {
      await wait(READ_INTERVAL_MS, signal)
      const found = await api.getIdentity()
      if (!found.ok) {
        problem.value = found.error
        return undefined
      }
      if (found.value !== undefined) return found.value
    }
    problem.value = WORDS.restoreWaiting
    return undefined
  }

  async function startRestore(words: readonly string[], signal: AbortSignal): Promise<PhoneIdentity | undefined> {
    const started = await api.startRestore(words)
    if (!started.ok) {
      problem.value = started.error
      return undefined
    }
    const identity = await readRestoredIdentity(signal)
    if (identity !== undefined) text.value = ''
    return identity
  }

  /** Restores the identity of the words in `text`; undefined when it was not restored, with `problem` saying why. */
  async function restore(): Promise<PhoneIdentity | undefined> {
    const words = readWords(text.value)
    if (isBusy.value || words.length !== WORD_COUNT) return undefined
    const controller = new AbortController()
    restoring = controller
    problem.value = ''
    isBusy.value = true
    try {
      return await startRestore(words, controller.signal)
    } catch (error) {
      if (!controller.signal.aborted) throw error
      return undefined
    } finally {
      if (restoring === controller) {
        restoring = undefined
        isBusy.value = false
      }
    }
  }

  /** Stops waiting for the restore and forgets the words. */
  function cancel(): void {
    restoring?.abort()
    restoring = undefined
    isBusy.value = false
    text.value = ''
    problem.value = ''
  }

  return { text, problem, isBusy, restore, cancel }
}
