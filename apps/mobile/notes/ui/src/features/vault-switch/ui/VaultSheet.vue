<script setup lang="ts">
/**
 * The sheet of vaults that the avatar opens, listed each time it opens: the vaults of the phone with the open one
 * marked and ending in "…", which opens what can be done with it, the synced vaults that are not on the phone yet,
 * "Settings" (emitted as `open-settings`) and "New vault". The name of a new or renamed vault is asked for with `name`; a
 * renamed one is emitted as `renamed`. Above them `VaultSheetHead` draws the `problems` slot and "Turn on sync", emitted
 * as `open-settings` with the account. What the sheet reads of the identity and the synced vaults is emitted as `sync-read` once each read is over: the
 * identity, undefined for none and null while it is not read, why they could not be read, empty when they were, and
 * whether a vault of the phone is synced. The vault the core opened from a choice is emitted as `opened`; a
 * vault that does not open is emitted as `failure`. `busy` is true while a vault opens, when the vault on
 * the screen is no longer the one the core serves.
 * The usage of the allowance is read each time the sheet opens; once it is known, a square after the actions shows it
 * and emits `open-settings` with the subscription.
 */
import { computed, onMounted, ref, watch } from 'vue'
import { Plus, Settings } from '@lucide/vue'
import { ActionSheet, InitialAvatar } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import type { SubscriptionApi } from '@/entities/subscription'
import type { VaultSync } from '@/entities/synced-vault'
import { useUsage, type UsageApi } from '@/entities/usage'
import type { Vault, VaultApi } from '@/entities/vault'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { VaultNaming } from '../lib/vaultNaming'
import { useVaultActions } from '../model/useVaultActions'
import { useVaultChoices } from '../model/useVaultChoices'
import { useVaultSwitch } from '../model/useVaultSwitch'
import UsageButton from './UsageButton.vue'
import VaultActions from './VaultActions.vue'
import VaultSheetHead from './VaultSheetHead.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  vaults: VaultApi
  identity: IdentityApi
  openId: string
  usage: UsageApi
  sync: VaultSync
  subscription: SubscriptionApi
}>()

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  opened: [vault: Vault]
  renamed: [vault: Vault]
  name: [naming: VaultNaming]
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
const actions = useVaultActions({
  vaults: props.vaults,
  sync: props.sync,
  subscription: props.subscription,
  switcher,
  getOpenId: () => props.openId,
  onRenamed: (vault) => emit('renamed', vault),
  onFailure: (failure) => emit('failure', failure),
})
const isMenuOpen = ref(false)
const { usage: used } = useUsage(props.usage, isOpen)
const { items, current, getChoice } = useVaultChoices(listing, () => props.openId)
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
  runInBackground(listing.load().then(actions.load), reportFailure)
}

function onChoose(id: string): void {
  runInBackground(switcher.choose(id), reportFailure)
}

function onFoot(id: string): void {
  if (id === 'settings') emit('open-settings')
  else emit('name', { kind: 'new', name: '', apply: onCreate })
}

function onCreate(name: string): void {
  runInBackground(switcher.create(name), reportFailure)
}

function onAskRename(): void {
  const name = actions.vault.value?.name ?? ''
  emit('name', { kind: 'rename', name, apply: onRename })
}

function onRename(name: string): void {
  runInBackground(actions.rename(name), reportFailure)
}

function onOpenFromHead(): void {
  isOpen.value = false
  emit('open-settings', 'account')
}

function onOpenUsage(): void {
  isOpen.value = false
  emit('open-settings', 'subscription')
}
</script>

<template>
  <ActionSheet
    v-model:open="isOpen"
    :title="t('vaults.title')"
    :items="items"
    :current="current"
    :away-label="t('vaults.notOnPhone')"
    :more-label="t('vaults.actions', { name: actions.name.value })"
    :foot-actions="footActions"
    is-menu
    @act="onChoose"
    @foot="onFoot"
    @more="isMenuOpen = true"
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
  <VaultActions v-model:open="isMenuOpen" :actions="actions" @rename="onAskRename" />
</template>
