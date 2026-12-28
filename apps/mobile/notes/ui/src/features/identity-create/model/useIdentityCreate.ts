import { ref, shallowRef } from 'vue'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/**
 * A new identity: the core makes 12 recovery words, the person writes them down, and `finish` creates the identity
 * from them. The words stay until `clear`, so the person still has them when the identity is not created; `finish`
 * creates the identity once and returns the same identity on every later call. Why the words were not made or the identity not created is reported to `onFailure`.
 */
export function useIdentityCreate(
  api: IdentityApi,
  onFailure: (failure: ActionFailure) => void = () => undefined,
) {
  const words = shallowRef<readonly string[]>([])
  const reportFailed = createFailureReporter(onFailure)
  const isBusy = ref(false)
  let created: PhoneIdentity | undefined

  /** Makes the words; false when the core made none. */
  async function start(): Promise<boolean> {
    const made = await api.generateWords()
    words.value = made.ok ? made.value : []
    if (!made.ok) reportFailed(t('identity.notCreated'), made.error)
    return made.ok
  }

  /** Creates the identity of the words; undefined when it was not created. */
  async function finish(): Promise<PhoneIdentity | undefined> {
    if (created !== undefined) return created
    if (isBusy.value || words.value.length === 0) return undefined
    isBusy.value = true
    try {
      const made = await api.createIdentity(words.value)
      if (!made.ok) {
        reportFailed(t('identity.notCreated'), made.error)
        return undefined
      }
      created = made.value
      return created
    } finally {
      isBusy.value = false
    }
  }

  function clear(): void {
    words.value = []
    created = undefined
  }

  return { words, isBusy, start, finish, clear }
}
