<script setup lang="ts">
/**
 * The head of the vault list, nothing while it has nothing to say: the `problems` slot; once the phone is known to
 * have no identity, "Turn on sync"; and what the list itself says when it is empty or not read.
 */
import { computed, useId } from 'vue'
import { CloudUpload } from '@lucide/vue'
import { t } from '@/shared/lib/t'
import type { useVaultListing } from '../model/useVaultListing'
import VaultListStatus from './VaultListStatus.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ listing: ReturnType<typeof useVaultListing> }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-settings': [] }>()

defineSlots<{ problems?: () => unknown }>()

/* --------------------------------- State ---------------------------------- */
const titleId = useId()
const hintId = useId()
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
    <button
      v-if="isUnlinked"
      type="button"
      class="vault-sheet-head__row"
      data-testid="turn-on-sync"
      :aria-labelledby="titleId"
      :aria-describedby="hintId"
      @click="emit('open-settings')"
    >
      <CloudUpload class="vault-sheet-head__lead" :size="24" aria-hidden="true" />
      <span>
        <span :id="titleId" class="vault-sheet-head__title">{{ t('vaults.turnOnSync') }}</span>
        <span :id="hintId" class="vault-sheet-head__hint">{{ t('vaults.turnOnSyncHint') }}</span>
      </span>
    </button>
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

.vault-sheet-head__row {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: var(--numen-sheet-row);
  padding: 0.5rem 0.75rem;
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: var(--numen-selection-match);
  color: var(--numen-ink);
  font: inherit;
  text-align: start;
  cursor: pointer;
}

.vault-sheet-head__row:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.vault-sheet-head__lead {
  flex: none;
  inline-size: var(--numen-sheet-lead);
  color: var(--numen-accent);
}

.vault-sheet-head__title {
  display: block;
  font-weight: var(--numen-weight-semibold);
}

.vault-sheet-head__hint {
  display: block;
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
