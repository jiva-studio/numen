import { ref } from 'vue'
import { parseRecoveryWords, type IdentityApi, type PhoneIdentity } from '@/entities/identity'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/** The number of recovery words. */
const WORD_COUNT = 12

/**
 * The restore of the identity of another device from its 12 recovery words: the words go to the core, which writes the
 * identity at once, and the phone reads it. The words are forgotten once the identity is restored or the person cancels. `problem`
 * says that the words are not valid; any other failure is reported to `onFailure`.
 */
export function useIdentityRestore(
  api: IdentityApi,
  onFailure: (failure: ActionFailure) => void = () => undefined,
) {
  const reportFailed = createFailureReporter(onFailure)
  const text = ref('')
  const problem = ref('')
  const isBusy = ref(false)

  async function restoreWords(words: readonly string[]): Promise<PhoneIdentity | undefined> {
    const started = await api.startRestore(words)
    if (!started.ok) {
      reportFailed(t('identityRestore.notRestored'), started.error)
      return undefined
    }
    if (started.value === 'invalidWords') {
      problem.value = t('identity.failures.invalidWords')
      return undefined
    }
    const found = await api.getIdentity()
    if (!found.ok) {
      reportFailed(t('identityRestore.notRead'), found.error)
      return undefined
    }
    if (found.value !== undefined) text.value = ''
    return found.value
  }

  /** Restores the identity of the words in `text`; undefined when it was not restored. */
  async function restore(): Promise<PhoneIdentity | undefined> {
    const words = parseRecoveryWords(text.value)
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
