import { ref, shallowRef } from 'vue'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'

/**
 * A new identity: the core makes 12 recovery words, the person writes them down, and `finish` creates the identity
 * from them. The words stay until `clear`, so the person still has them when the identity is not created; `finish`
 * creates the identity once and returns the same identity on every later call.
 */
export function useIdentityCreate(api: IdentityApi) {
  const words = shallowRef<readonly string[]>([])
  const problem = ref('')
  const isBusy = ref(false)
  let created: PhoneIdentity | undefined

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
    if (created !== undefined) return created
    if (isBusy.value || words.value.length === 0) return undefined
    isBusy.value = true
    problem.value = ''
    try {
      const made = await api.createIdentity(words.value)
      if (!made.ok) {
        problem.value = made.error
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
    problem.value = ''
    created = undefined
  }

  return { words, problem, isBusy, start, finish, clear }
}
