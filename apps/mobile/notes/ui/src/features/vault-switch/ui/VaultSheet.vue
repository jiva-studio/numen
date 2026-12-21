<script setup lang="ts">
/**
 * The sheet of vaults that the avatar opens, listed each time it opens: the vaults of the phone with the open one
 * marked, the synced vaults that are not on the phone yet, "Settings" (emitted as `open-settings`) and "New vault";
 * once the phone is known to have no identity, "Turn on sync" (emitted as `open-settings` too) heads the list. While
 * the open vault syncs and another vault is on the phone, "Remove from this phone" removes it from the phone and opens
 * another. The vault the core opened from a choice or in place of the removed one is emitted as `opened`; a vault that
 * does not open or leave is emitted as `error` with the reason. `busy` is true while a vault opens, when the vault on
 * the screen is no longer the one the core serves. The `health` slot is drawn at the head of the list, above "Turn on
 * sync"; while it is given, a failed listing of the synced vaults is not shown, as it follows from the same failure.
 */
import { computed, onMounted, useSlots, watch } from 'vue'
import { Cloud, Settings, Trash2 } from '@lucide/vue'
import { ChoiceSheet, SheetButton } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { IdentityApi } from '@/entities/identity'
import type { Vault, VaultApi } from '@/entities/vault'
import { getVaultSections } from '../lib/sections'
import { useVaultSwitch } from '../model/useVaultSwitch'
import { WORDS } from '../words'
import VaultListStatus from './VaultListStatus.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ vaults: VaultApi; identity: IdentityApi; openId: string }>()

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  opened: [vault: Vault]
  error: [text: string]
  busy: [isBusy: boolean]
  'open-settings': []
}>()

defineSlots<{ health?: () => unknown }>()
const slots = useSlots()

/* --------------------------------- State ---------------------------------- */
const switcher = useVaultSwitch(props.vaults, props.identity, (vault) => emit('opened', vault))
const { listing } = switcher
const sections = computed(() =>
  getVaultSections(listing.vaults.value, listing.synced.value.away, props.openId, WORDS.vaults),
)

const isEmpty = computed(
  () => listing.vaults.value.length === 0 && listing.synced.value.away.length === 0,
)
const isLoading = computed(() => listing.isLoadingLocal.value || listing.isLoadingSync.value)
const canRemove = computed(
  () => listing.vaults.value.length > 1 && listing.synced.value.syncingIds.includes(props.openId),
)

/* --------------------------------- Hooks ---------------------------------- */
onMounted(onLoad)
watch(isOpen, (open) => {
  if (open && !isLoading.value) onLoad()
})
watch(switcher.isBusy, (isBusy) => emit('busy', isBusy))
watch(switcher.problem, (text) => {
  if (text) emit('error', text)
})

/* -------------------------------- Handlers -------------------------------- */
function onLoad(): void {
  runInBackground(listing.load(), reportFailure)
}

function onChoose(id: string): void {
  runInBackground(switcher.choose(id), reportFailure)
}

function onCreate(): void {
  runInBackground(switcher.create(), reportFailure)
}

function onRemove(close: () => void): void {
  close()
  runInBackground(switcher.removeFromPhone(props.openId, props.openId), reportFailure)
}

function onOpenSettings(close: () => void): void {
  close()
  emit('open-settings')
}

/* -------------------------------- Helpers --------------------------------- */
function getListingProblem(): string {
  if (listing.localProblem.value) return listing.localProblem.value
  return listing.syncProblem.value && !slots.health ? WORDS.syncedNotListed : ''
}
</script>

<template>
  <ChoiceSheet
    v-model:open="isOpen"
    :title="WORDS.vaults"
    :sections="sections"
    :action-label="WORDS.newVault"
    :current-label="WORDS.openNow"
    :away-label="WORDS.notOnPhone"
    @choose="onChoose"
    @act="onCreate"
  >
    <template
      v-if="listing.isLinked.value === false || $slots.health || isEmpty || getListingProblem()"
      #head="{ close }"
    >
      <slot name="health" />
      <button
        v-if="listing.isLinked.value === false"
        type="button"
        class="vault-sheet__row"
        data-testid="turn-on-sync"
        @click="onOpenSettings(close)"
      >
        <Cloud class="vault-sheet__lead" :size="20" aria-hidden="true" />
        {{ WORDS.turnOnSync }}
      </button>
      <VaultListStatus
        v-if="isEmpty || getListingProblem()"
        :is-loading="isEmpty && isLoading && !getListingProblem()"
        :problem="getListingProblem()"
        :is-empty="isEmpty"
      />
    </template>
    <template #end="{ close }">
      <SheetButton
        v-if="canRemove"
        :label="WORDS.removeFromPhone"
        :icon="Trash2"
        data-testid="remove-from-phone"
        @click="onRemove(close)"
      />
      <SheetButton
        :label="WORDS.settings"
        :icon="Settings"
        data-testid="open-settings"
        @click="onOpenSettings(close)"
      />
    </template>
  </ChoiceSheet>
</template>

<style scoped>
.vault-sheet__row {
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

.vault-sheet__row:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.vault-sheet__lead {
  flex: none;
  inline-size: var(--numen-sheet-lead);
}
</style>
