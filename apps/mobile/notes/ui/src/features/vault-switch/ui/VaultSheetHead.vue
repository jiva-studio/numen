<script setup lang="ts">
/** The head of the vault list: the tile of the account, the `problems` slot, and what the list says when it is empty or not read. */
import { computed } from 'vue'
import type { AccountTile } from '../lib/accountTile'
import type { useVaultListing } from '../model/useVaultListing'
import AccountCard from './AccountCard.vue'
import VaultListStatus from './VaultListStatus.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ listing: ReturnType<typeof useVaultListing>; tile: AccountTile }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-settings': [section?: AccountTile['section']] }>()

defineSlots<{ problems?: () => unknown }>()

/* --------------------------------- State ---------------------------------- */
const problem = computed(() => props.listing.localProblem.value)
const isEmpty = computed(
  () => props.listing.vaults.value.length === 0 && props.listing.synced.value.away.length === 0,
)
const isLoading = computed(
  () => props.listing.isLoadingLocal.value || props.listing.isLoadingSync.value,
)
</script>

<template>
  <div class="vault-sheet-head">
    <AccountCard :tile="tile" @open-settings="emit('open-settings', $event)" />
    <slot name="problems" />
    <VaultListStatus
      v-if="isEmpty || problem"
      :is-loading="isEmpty && isLoading && !problem"
      :problem="problem"
      :is-empty="isEmpty"
    />
  </div>
</template>

<style scoped>
.vault-sheet-head {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  margin-block-end: var(--numen-sheet-inset);
}
</style>
