<script setup lang="ts">
/**
 * The sheet of vaults that the avatar opens, listed each time it opens: the vaults of the phone with the open one
 * marked, the synced vaults that are not on the phone yet, "Settings" (emitted as
 * `open-settings`) and "New vault". Above them `VaultSheetHead` draws the `problems` slot and "Turn on sync", emitted
 * as `open-settings` with the account. What the sheet reads of the identity and the synced vaults is emitted as `sync-read` once each read is over: the
 * identity, undefined for none and null while it is not read, why they could not be read, empty when they were, and
 * whether a vault of the phone is synced. The vault the core opened from a choice is emitted as `opened`; a
 * vault that does not open is emitted as `failure`. `busy` is true while a vault opens, when the vault on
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
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { getVaultSections } from '../lib/sections'
import { useVaultSwitch } from '../model/useVaultSwitch'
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
  failure: [failure: ActionFailure]
  busy: [isBusy: boolean]
  'open-settings': [section?: 'account' | 'subscription']
  'sync-read': [identity: PhoneIdentity | null | undefined, problem: string, isVaultSynced: boolean]
}>()

defineSlots<{ problems?: () => unknown }>()

/* --------------------------------- State ---------------------------------- */
const switcher = useVaultSwitch(
  props.vaults,
  props.identity,
  (vault) => emit('opened', vault),
  (failure) => emit('failure', failure),
)
const { listing } = switcher
const { usage: used } = useUsage(props.usage, isOpen)
const sections = computed(() =>
  getVaultSections(
    listing.vaults.value,
    listing.synced.value.away,
    props.openId,
    t('vaults.title'),
  ),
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
const footActions = computed(() => [
  { id: 'settings', text: t('settings.title'), icon: Settings, testId: 'open-settings' },
  { id: 'new', text: t('vaults.newVaultButton'), icon: Plus },
])
const isLoading = computed(() => listing.isLoadingLocal.value || listing.isLoadingSync.value)

/* --------------------------------- Hooks ---------------------------------- */
onMounted(onLoad)
watch(isOpen, (open) => {
  if (open && !isLoading.value) onLoad()
})
watch(listing.isLoadingSync, (isReading) => {
  if (isReading) return
  const isVaultSynced = listing.synced.value.syncingIds.length > 0
  emit('sync-read', listing.phoneIdentity.value, listing.syncProblem.value, isVaultSynced)
})
watch(switcher.isBusy, (isBusy) => emit('busy', isBusy))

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
  emit('open-settings', 'account')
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
    :title="t('vaults.title')"
    :items="items"
    :current="current"
    :current-label="t('vaults.openNow')"
    :away-label="t('vaults.notOnPhone')"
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
