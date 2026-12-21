import { ref } from 'vue'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import { readWords } from '../lib/readWords'

/** The number of recovery words. */
const WORD_COUNT = 12

/**
 * The restore of the identity of another device from its 12 recovery words: the words go to the core, which writes the
 * identity at once, and the phone reads it. The words are forgotten once the identity is restored or the person cancels.
 */
export function useIdentityRestore(api: IdentityApi) {
  const text = ref('')
  const problem = ref('')
  const isBusy = ref(false)

  async function restoreWords(words: readonly string[]): Promise<PhoneIdentity | undefined> {
    const started = await api.startRestore(words)
    if (!started.ok) {
      problem.value = started.error
      return undefined
    }
    const found = await api.getIdentity()
    if (!found.ok) {
      problem.value = found.error
      return undefined
    }
    if (found.value !== undefined) text.value = ''
    return found.value
  }

  /** Restores the identity of the words in `text`; undefined when it was not restored, with `problem` saying why. */
  async function restore(): Promise<PhoneIdentity | undefined> {
    const words = readWords(text.value)
    if (isBusy.value || words.length !== WORD_COUNT) return undefined
    problem.value = ''
    isBusy.value = true
    try {
      return await restoreWords(words)
    } finally {
      isBusy.value = false
    }
  }

  /** Forgets the words. */
  function cancel(): void {
    text.value = ''
    problem.value = ''
  }

  return { text, problem, isBusy, restore, cancel }
}
