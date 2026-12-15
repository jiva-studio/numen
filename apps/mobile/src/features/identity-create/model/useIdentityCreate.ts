import { ref, shallowRef } from 'vue'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'

/**
 * A new identity: the core makes 12 recovery words, the person saves them, and `finish` creates the identity from
 * them. The words are forgotten once the identity exists or the person cancels.
 */
export function useIdentityCreate(api: IdentityApi) {
  const words = shallowRef<readonly string[]>([])
  const problem = ref('')
  const isBusy = ref(false)

  /** Makes the words; false when the core made none, with `problem` saying why. */
  async function start(): Promise<boolean> {
    problem.value = ''
    const made = await api.generateWords()
    words.value = made.ok ? made.value : []
    if (!made.ok) problem.value = made.error
    return made.ok
  }

  /** Creates the identity of the words; undefined when it was not created, with `problem` saying why. */
  async function finish(): Promise<PhoneIdentity | undefined> {
    if (isBusy.value || words.value.length === 0) return undefined
    isBusy.value = true
    problem.value = ''
    try {
      const created = await api.createIdentity(words.value)
      if (!created.ok) {
        problem.value = created.error
        return undefined
      }
      words.value = []
      return created.value
    } finally {
      isBusy.value = false
    }
  }

  function cancel(): void {
    words.value = []
    problem.value = ''
  }

  return { words, problem, isBusy, start, finish, cancel }
}
