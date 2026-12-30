<script setup lang="ts">
/**
 * The sheet of vaults that the avatar opens, listed each time it opens: the vaults of the phone with the open one
 * marked, and the synced vaults that are not on the phone yet. Above them `VaultSheetHead` draws the account and the
 * `problems` slot; its buttons are emitted as `open-settings` with the section they open, none for the first page.
 * What the sheet reads of the identity and the synced vaults is emitted as `sync-read` once each read is over: the
 * identity, undefined for none and null while it is not read, why they could not be read, empty when they were, and
 * whether a vault of the phone is synced. The vault the core opened from a choice is emitted as `opened`; a
 * vault that does not open is emitted as `failure`. `busy` is true while a vault opens, when the vault on
 * the screen is no longer the one the core serves. The usage of the allowance is read each time the sheet opens.
 */
import { computed, onMounted, watch } from 'vue'
import { ActionSheet, InitialAvatar } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import type { SubscriptionApi } from '@/entities/subscription'
import { useUsage, type UsageApi } from '@/entities/usage'
import type { Vault, VaultApi } from '@/entities/vault'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { getAccountTile, type AccountTile } from '../lib/accountTile'
import { useVaultChoices } from '../model/useVaultChoices'
import { useVaultSwitch } from '../model/useVaultSwitch'
import VaultSheetHead from './VaultSheetHead.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  menu: {
    readonly vaults: VaultApi
    readonly usage: UsageApi
    readonly subscription: SubscriptionApi
  }
  identity: IdentityApi
  openId: string
}>()

const isOpen = defineModel<boolean>('open', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  opened: [vault: Vault]
  failure: [failure: ActionFailure]
  busy: [isBusy: boolean]
  'open-settings': [section?: AccountTile['section']]
  'sync-read': [identity: PhoneIdentity | null | undefined, problem: string, isVaultSynced: boolean]
}>()

defineSlots<{ problems?: () => unknown }>()

/* --------------------------------- State ---------------------------------- */
const switcher = useVaultSwitch(
  props.menu.vaults,
  props.identity,
  (vault) => emit('opened', vault),
  (failure) => emit('failure', failure),
)
const { listing } = switcher
const { usage: used } = useUsage(props.menu.usage, isOpen)
const { items, current, getChoice } = useVaultChoices(listing, () => props.openId)
const tile = computed(() => {
  const { known, current: subscription } = props.menu.subscription
  const plan = known.value?.plans.find((one) => one.id === subscription.value?.planId)
  return getAccountTile({
    identity: listing.phoneIdentity.value,
    subscription: subscription.value,
    planName: plan?.name ?? '',
    usage: used.value,
  })
})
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

function onOpenSettings(section?: AccountTile['section']): void {
  isOpen.value = false
  emit('open-settings', section)
}
</script>

<template>
  <ActionSheet
    v-model:open="isOpen"
    :title="t('vaults.title')"
    :items="items"
    :current="current"
    :away-label="t('vaults.notOnPhone')"
    is-menu
    @act="onChoose"
  >
    <template #lead="{ item }">
      <InitialAvatar
        :initial="getChoice(item.id)?.initial ?? ''"
        :hue="getChoice(item.id)?.hue ?? 1"
        size="row"
        :is-outlined="item.isAway === true"
      />
    </template>
    <VaultSheetHead :listing="listing" :tile="tile" @open-settings="onOpenSettings">
      <template v-if="$slots.problems" #problems>
        <slot name="problems" />
      </template>
    </VaultSheetHead>
  </ActionSheet>
</template>
