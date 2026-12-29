<script setup lang="ts">
/**
 * The head of the vault list, nothing while it has nothing to say: the `problems` slot; once the phone is known to
 * have no identity, "Turn on sync"; and what the list itself says when it is empty or not read.
 */
import { computed } from 'vue'
import { CloudUpload } from '@lucide/vue'
import { ActionRow } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { useVaultListing } from '../model/useVaultListing'
import VaultListStatus from './VaultListStatus.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ listing: ReturnType<typeof useVaultListing> }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-settings': [] }>()

defineSlots<{ problems?: () => unknown }>()

/* --------------------------------- State ---------------------------------- */
const isUnlinked = computed(() => props.listing.phoneIdentity.value === undefined)
const problem = computed(() => props.listing.localProblem.value)
const isEmpty = computed(
  () => props.listing.vaults.value.length === 0 && props.listing.synced.value.away.length === 0,
)
const isLoading = computed(
  () => props.listing.isLoadingLocal.value || props.listing.isLoadingSync.value,
)
</script>

<template>
  <div
    v-if="isUnlinked || $slots.problems || isEmpty || problem"
    class="vault-sheet-head"
    :class="{ 'vault-sheet-head--unlinked': isUnlinked }"
  >
    <slot name="problems" />
    <ActionRow
      v-if="isUnlinked"
      :title="t('vaults.turnOnSync')"
      :detail="t('vaults.turnOnSyncHint')"
      :icon="CloudUpload"
      is-tinted
      data-testid="turn-on-sync"
      @click="emit('open-settings')"
    />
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
}

.vault-sheet-head--unlinked {
  margin-block-end: var(--numen-sheet-inset);
}

.vault-sheet-head:not(.vault-sheet-head--unlinked)::after {
  margin: 0.25rem 0.75rem 0.5rem;
  border-block-start: 1px solid var(--numen-rule);
  content: '';
}
</style>
