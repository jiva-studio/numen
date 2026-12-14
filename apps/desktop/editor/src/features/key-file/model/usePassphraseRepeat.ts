/** The passphrase that will protect the keys and its repeat: complete once both are the same. */
import { computed, ref } from 'vue'
import { isPassphraseMismatch, isPassphraseSet } from '../lib/isPassphraseSet'

export function usePassphraseRepeat() {
  const passphrase = ref('')
  const confirmation = ref('')
  const isComplete = computed(() => isPassphraseSet(passphrase.value, confirmation.value))
  const isMismatch = computed(() => isPassphraseMismatch(passphrase.value, confirmation.value))
  return { passphrase, confirmation, isComplete, isMismatch }
}
