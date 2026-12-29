import { computed, type Ref } from 'vue'
import type { FloatingBarWords } from '@numen/mobile-ui'
import { getNamingWords, useVaultNaming, type VaultNaming } from '@/features/vault-switch'

interface BarFieldModels {
  readonly naming: Ref<VaultNaming | null>
  readonly query: Ref<string>
  readonly isSearching: Ref<boolean>
}

/**
 * The field of the bar: the search, or the name of a vault while `naming` asks for one, which leaves the search as it
 * is. Closing the field then ends the naming.
 */
export function useBarField(
  { naming, query, isSearching }: BarFieldModels,
  getWords: () => FloatingBarWords,
) {
  const vaultName = useVaultNaming(naming)
  return {
    vaultName,
    words: computed<FloatingBarWords>(() => ({
      ...getWords(),
      ...(naming.value ? getNamingWords() : {}),
    })),
    fieldText: computed({
      get: () => (naming.value ? vaultName.name.value : query.value),
      set: (text) => {
        if (naming.value) vaultName.name.value = text
        else query.value = text
      },
    }),
    isFieldOpen: computed({
      get: () => naming.value !== null || isSearching.value,
      set: (open) => {
        if (naming.value) naming.value = null
        else isSearching.value = open
      },
    }),
  }
}
