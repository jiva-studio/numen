<script setup lang="ts">
/**
 * The sheet of vaults that the avatar opens, listed each time it opens: the vaults of the phone with the open one
 * marked, the synced vaults that are not on the phone yet, "Settings" (emitted as
 * `open-settings`) and "New vault"; once the phone is known to have no identity, "Turn on sync" (emitted as
 * `open-settings` too) heads the list. The vault the core opened from a choice is emitted as `opened`; a vault that
 * does not open is emitted as `error` with the reason. `busy` is true while a vault opens, when the vault on the
 * screen is no longer the one the core serves. The `health` slot is drawn at the head of the list, above "Turn on
 * sync"; while it is given, a failed listing of the synced vaults is not shown, as it follows from the same failure.
 * The usage of the allowance is read each time the sheet opens; once it is known, a square after the actions shows it
 * and emits `open-settings` with the subscription.
 */
import { computed, onMounted, useSlots, watch } from 'vue'
import { Cloud, Plus, Settings } from '@lucide/vue'
import {
  ActionSheet,
  InitialAvatar,
  type SheetAction,
  type SheetChoice,
} from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { IdentityApi } from '@/entities/identity'
import { useUsage, type UsageApi } from '@/entities/usage'
import type { Vault, VaultApi } from '@/entities/vault'
import { getVaultSections } from '../lib/sections'
import { useVaultSwitch } from '../model/useVaultSwitch'
import { WORDS } from '../words'
import UsageButton from './UsageButton.vue'
import VaultListStatus from './VaultListStatus.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  vaults: VaultApi
  identity: IdentityApi
  openId: string
  usage: UsageApi
}>()

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  opened: [vault: Vault]
  error: [text: string]
  busy: [isBusy: boolean]
  'open-settings': [section?: 'subscription']
}>()

defineSlots<{ health?: () => unknown }>()
const slots = useSlots()

/* --------------------------------- State ---------------------------------- */
const switcher = useVaultSwitch(props.vaults, props.identity, (vault) => emit('opened', vault))
const { listing } = switcher
const { usage: used } = useUsage(props.usage, isOpen)
const sections = computed(() =>
  getVaultSections(listing.vaults.value, listing.synced.value.away, props.openId, WORDS.vaults),
)

const choices = computed(() => sections.value.flatMap((section) => section.choices))
const items = computed<readonly SheetAction[]>(() =>
  choices.value.map((one) => ({
    id: one.id,
    text: one.name,
    detail: one.meta,
    isAway: one.isAway,
  })),
)
const current = computed(() => choices.value.find((one) => one.isCurrent)?.id ?? '')
const footActions = [
  { id: 'settings', text: WORDS.settings, icon: Settings, testId: 'open-settings' },
  { id: 'new', text: WORDS.newVault, icon: Plus },
]
const isEmpty = computed(
  () => listing.vaults.value.length === 0 && listing.synced.value.away.length === 0,
)
const isLoading = computed(() => listing.isLoadingLocal.value || listing.isLoadingSync.value)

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

function onFoot(id: string): void {
  if (id === 'settings') emit('open-settings')
  else runInBackground(switcher.create(), reportFailure)
}

function onOpenSettings(): void {
  isOpen.value = false
  emit('open-settings')
}

function onOpenUsage(): void {
  isOpen.value = false
  emit('open-settings', 'subscription')
}

/* -------------------------------- Helpers --------------------------------- */
function getListingProblem(): string {
  if (listing.localProblem.value) return listing.localProblem.value
  return listing.syncProblem.value && !slots.health ? WORDS.syncedNotListed : ''
}

function getListingDetail(): string {
  return listing.localProblem.value || !getListingProblem() ? '' : listing.syncProblem.value
}

function getChoice(id: string): SheetChoice | undefined {
  return choices.value.find((one) => one.id === id)
}
</script>

<template>
  <ActionSheet
    v-model:open="isOpen"
    :title="WORDS.vaults"
    :items="items"
    :current="current"
    :current-label="WORDS.openNow"
    :away-label="WORDS.notOnPhone"
    :foot-actions="footActions"
    is-menu
    @act="onChoose"
    @foot="onFoot"
  >
    <template #lead="{ item }">
      <InitialAvatar
        :initial="getChoice(item.id)?.initial ?? ''"
        :hue="getChoice(item.id)?.hue ?? 1"
        size="row"
        :is-outlined="item.isAway === true"
      />
    </template>
    <template v-if="listing.isLinked.value === false || $slots.health || isEmpty || getListingProblem()">
      <slot name="health" />
      <button
        v-if="listing.isLinked.value === false"
        type="button"
        class="vault-sheet__row"
        data-testid="turn-on-sync"
        @click="onOpenSettings"
      >
        <Cloud class="vault-sheet__lead" :size="20" aria-hidden="true" />
        {{ WORDS.turnOnSync }}
      </button>
      <VaultListStatus
        v-if="isEmpty || getListingProblem()"
        :is-loading="isEmpty && isLoading && !getListingProblem()"
        :problem="getListingProblem()"
        :detail="getListingDetail()"
        :is-empty="isEmpty"
      />
      <div class="vault-sheet__rule" />
    </template>
    <template #foot-end>
      <UsageButton v-if="used" :usage="used" @click="onOpenUsage" />
    </template>
  </ActionSheet>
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

.vault-sheet__rule {
  margin: 0.5rem 0.75rem;
  border-block-start: 1px solid var(--numen-rule);
}

.vault-sheet__lead {
  flex: none;
  inline-size: var(--numen-sheet-lead);
}
</style>
