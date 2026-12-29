import { computed, ref, watch, type Ref } from 'vue'
import { getNamingButton, type VaultNaming } from '../lib/vaultNaming'

/** The field that asks for the name of a vault: what is typed in it, its button, and `apply`, which gives the name. */
export function useVaultNaming(naming: Ref<VaultNaming | null>) {
  const name = ref('')
  watch(
    naming,
    (asked) => {
      name.value = asked?.name ?? ''
    },
    { immediate: true, flush: 'sync' },
  )
  const button = computed(() => naming.value && getNamingButton(naming.value, name.value))

  function apply(): void {
    const asked = naming.value
    if (!asked || !button.value?.canApply) return
    const typed = name.value.trim()
    naming.value = null
    asked.apply(typed)
  }

  return { name, button, apply }
}
