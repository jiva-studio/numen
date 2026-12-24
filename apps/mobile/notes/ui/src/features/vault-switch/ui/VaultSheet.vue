<script setup lang="ts">
/**
 * The sheet of vaults that the avatar opens, listed each time it opens: the vaults of the phone with the open one
 * marked, the synced vaults that are not on the phone yet, "Settings" (emitted as
 * `open-settings`) and "New vault". Above them `VaultSheetHead` draws the `problems` slot and "Turn on sync", emitted
 * as `open-settings` too. What the sheet reads of the identity and the synced vaults is emitted as `sync-read`: the
 * identity, undefined for none and null while it is not read, and why they could not be read, empty when they were. The vault the core opened from a choice is emitted as `opened`; a
 * vault that does not open is emitted as `error` with the reason. `busy` is true while a vault opens, when the vault on
 * the screen is no longer the one the core serves.
 * The usage of the allowance is read each time the sheet opens; once it is known, a square after the actions shows it
 * and emits `open-settings` with the subscription.
 */
import { computed, onMounted, watch } from 'vue'
import { Plus, Settings } from '@lucide/vue'
import { ActionSheet, InitialAvatar, type SheetAction, type SheetChoice } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import { useUsage, type UsageApi } from '@/entities/usage'
import type { Vault, VaultApi } from '@/entities/vault'
import { getVaultSections } from '../lib/sections'
import { useVaultSwitch } from '../model/useVaultSwitch'
import { WORDS } from '../words'
import UsageButton from './UsageButton.vue'
import VaultSheetHead from './VaultSheetHead.vue'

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
  'sync-read': [identity: PhoneIdentity | null | undefined, problem: string]
}>()

defineSlots<{ problems?: () => unknown }>()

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
const isLoading = computed(() => listing.isLoadingLocal.value || listing.isLoadingSync.value)

/* --------------------------------- Hooks ---------------------------------- */
onMounted(onLoad)
watch(isOpen, (open) => {
  if (open && !isLoading.value) onLoad()
})
watch([listing.phoneIdentity, listing.syncProblem], ([identity, problem]) =>
  emit('sync-read', identity, problem),
)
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

function onOpenFromHead(): void {
  isOpen.value = false
  emit('open-settings')
}

function onOpenUsage(): void {
  isOpen.value = false
  emit('open-settings', 'subscription')
}

/* -------------------------------- Helpers --------------------------------- */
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
    <VaultSheetHead :listing="listing" @open-settings="onOpenFromHead">
      <template v-if="$slots.problems" #problems>
        <slot name="problems" />
      </template>
    </VaultSheetHead>
    <template #foot-end>
      <UsageButton v-if="used" :usage="used" @click="onOpenUsage" />
    </template>
  </ActionSheet>
</template>
