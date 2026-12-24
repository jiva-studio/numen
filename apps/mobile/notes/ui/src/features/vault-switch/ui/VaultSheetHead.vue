<script setup lang="ts">
/**
 * The head of the vault list, nothing while it has nothing to say: the `health` slot; while the identity of the phone
 * has no backup, "Back up your identity"; once the phone is known to have no identity, "Turn on sync"; and what the
 * list itself says when it is empty or not read. While `health` is given, a failed listing of the synced vaults is
 * not shown, as it follows from the same failure.
 */
import { computed, useSlots } from 'vue'
import { Cloud } from '@lucide/vue'
import { SheetStatus } from '@numen/mobile-ui'
import type { useVaultListing } from '../model/useVaultListing'
import { WORDS } from '../words'
import VaultListStatus from './VaultListStatus.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ listing: ReturnType<typeof useVaultListing> }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-settings': [section?: 'account'] }>()

defineSlots<{ health?: () => unknown }>()
const slots = useSlots()

/* --------------------------------- State ---------------------------------- */
const isUnlinked = computed(() => props.listing.phoneIdentity.value === undefined)
const needsBackup = computed(() => props.listing.phoneIdentity.value?.isBackedUp === false)
const isEmpty = computed(
  () => props.listing.vaults.value.length === 0 && props.listing.synced.value.away.length === 0,
)
const isLoading = computed(
  () => props.listing.isLoadingLocal.value || props.listing.isLoadingSync.value,
)

/* -------------------------------- Helpers --------------------------------- */
function getListingProblem(): string {
  const { localProblem, syncProblem } = props.listing
  if (localProblem.value) return localProblem.value
  return syncProblem.value && !slots.health ? WORDS.syncedNotListed : ''
}

function getListingDetail(): string {
  const { localProblem, syncProblem } = props.listing
  return localProblem.value || !getListingProblem() ? '' : syncProblem.value
}
</script>

<template>
  <div
    v-if="isUnlinked || needsBackup || $slots.health || isEmpty || getListingProblem()"
    class="vault-sheet-head"
  >
    <slot name="health" />
    <SheetStatus
      v-if="needsBackup"
      :title="WORDS.backupTitle"
      :detail="WORDS.backupText"
      tone="caution"
      is-tappable
      @open="emit('open-settings', 'account')"
    />
    <button
      v-if="isUnlinked"
      type="button"
      class="vault-sheet-head__row"
      data-testid="turn-on-sync"
      @click="emit('open-settings')"
    >
      <Cloud class="vault-sheet-head__lead" :size="20" aria-hidden="true" />
      {{ WORDS.turnOnSync }}
    </button>
    <VaultListStatus
      v-if="isEmpty || getListingProblem()"
      :is-loading="isEmpty && isLoading && !getListingProblem()"
      :problem="getListingProblem()"
      :detail="getListingDetail()"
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

.vault-sheet-head::after {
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
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  font-weight: var(--numen-weight-semibold);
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
}
</style>
