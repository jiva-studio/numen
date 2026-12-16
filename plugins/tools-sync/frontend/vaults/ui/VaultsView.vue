<script setup lang="ts">
/**
 * The card "Synced vaults" of the plugin's settings: the vaults of this device that sync, each with a calm
 * status in words. It only reads: a vault gets in the list from the file tree. A device with no identity does not use
 * Numen Sync, so the card is not drawn there. A device with no vault is asked to create one first.
 */
import { computed, onMounted, onUnmounted, ref, type Ref } from 'vue'
import { Cloud, FolderPlus, TriangleAlert } from '@lucide/vue'
import { Button, EmptyBlock, getCurrentDate, IslandCard, type MenuItem } from '@numen/ui'
import type { VaultsClient } from '../api/vaults'
import { getErrorMessage } from '../../api/failure'
import type { VaultRow as CloudRow } from '../model/vaultRow'
import type { StatusStore } from '../model/statusStore'
import { useVaults } from '../model/vaults'
import { WORDS as words } from '../../words'
import DeleteCloudCopyDialog from './DeleteCloudCopyDialog.vue'
import EndSyncDialog from './EndSyncDialog.vue'
import RemoveFilesDialog from './RemoveFilesDialog.vue'
import VaultRowSkeleton from './VaultRowSkeleton.vue'
import VaultsList from './VaultsList.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  client?: VaultsClient
  now?: () => Date
  getVault?: (remoteId: string) => void
  knownRowCount?: Ref<number>
  store?: Pick<StatusStore, 'change' | 'refresh'> | undefined
  hasVault?: Ref<boolean>
  createVault?: () => void
}>()

/* --------------------------------- State ---------------------------------- */
const model = useVaults({
  client: props.client,
  now: props.now ?? getCurrentDate,
  knownRowCount: props.knownRowCount,
  store: props.store,
  hasVault: props.hasVault,
})
const { status, error, cloudProblem, hasIdentity, hasVault, rows, skeletonRows, pendingStop, pendingDelete } =
  model.state
const {
  load,
  watch,
  resolveDeletions,
  askStop,
  cancelStop,
  confirmStop,
  askDelete,
  cancelDelete,
  confirmDelete,
} = model.actions
const STOP_ITEMS: readonly MenuItem[] = [{ id: 'stop', text: words.stopSyncing, group: 'danger' }]
const DELETE_ITEM: MenuItem = { id: 'delete', text: words.deleteCloudItem, group: 'danger' }
const SYNC_ITEM: MenuItem = { id: 'sync', text: words.syncToDevice }
const CLOUD_ITEMS: readonly MenuItem[] =
  props.getVault === undefined ? [DELETE_ITEM] : [SYNC_ITEM, DELETE_ITEM]
const pendingRemoval = ref<{ id: string; pauseId: string; name: string } | null>(null)
const problem = computed(() => (status.value === 'error' ? '' : error.value || cloudProblem.value))

/* --------------------------------- Hooks ---------------------------------- */
let stopWatching: (() => void) | undefined

onMounted(() => {
  stopWatching = watch()
})

onUnmounted(() => {
  stopWatching?.()
})

/* -------------------------------- Handlers -------------------------------- */
function onResolve(vaultId: string, pauseId: string, choice: 'remove' | 'keep'): void {
  resolveDeletions(vaultId, pauseId, choice).catch(report)
}

function onAskRemove(id: string, pauseId: string, name: string): void {
  pendingRemoval.value = { id, pauseId, name }
}

function onCancelRemove(): void {
  pendingRemoval.value = null
}

function onConfirmRemove(): void {
  const removal = pendingRemoval.value
  pendingRemoval.value = null
  if (removal !== null) onResolve(removal.id, removal.pauseId, 'remove')
}

function onChooseCloud(row: CloudRow, itemId: string): void {
  if (itemId === 'sync') props.getVault?.(row.remoteId)
  else askDelete(row)
}

function onConfirmStop(deleteCloudCopy: boolean): void {
  confirmStop(deleteCloudCopy).catch(report)
}

function onConfirmDelete(): void {
  confirmDelete().catch(report)
}

function onRetry(): void {
  load().catch(report)
}

/* --------------------------------- Helpers -------------------------------- */
function report(failure: unknown): void {
  error.value = getErrorMessage(failure)
}
</script>

<template>
  <IslandCard
    v-if="hasIdentity"
    class="sync-card"
    :title="words.vaultsTitle"
    :aria-label="words.vaultsTitle"
  >
    <ul v-if="status === 'loading'" class="sync-card__list" aria-busy="true">
      <VaultRowSkeleton v-for="index in skeletonRows" :key="index" />
    </ul>
    <EmptyBlock
      v-else-if="status === 'error'"
      role="alert"
      :icon="TriangleAlert"
      :title="words.loadFailedTitle"
      :text="error === '' ? words.loadFailed : error"
    >
      <Button variant="ghost" size="small" @click="onRetry">{{ words.tryAgain }}</Button>
    </EmptyBlock>
    <EmptyBlock
      v-else-if="!hasVault"
      :icon="FolderPlus"
      :title="words.noLocalVaultTitle"
      :text="words.noLocalVaultText"
    >
      <Button v-if="createVault !== undefined" size="small" @click="createVault">
        {{ words.createVault }}
      </Button>
    </EmptyBlock>
    <EmptyBlock v-else-if="problem !== ''" role="alert" :icon="TriangleAlert" :title="problem">
      <Button variant="ghost" size="small" @click="onRetry">{{ words.tryAgain }}</Button>
    </EmptyBlock>
    <EmptyBlock
      v-else-if="rows.length === 0"
      :icon="Cloud"
      :title="words.noVaultsTitle"
      :text="words.noVaultsText"
    />
    <VaultsList
      v-else
      :rows="rows"
      :stop-items="STOP_ITEMS"
      :cloud-items="CLOUD_ITEMS"
      @ask-remove="onAskRemove"
      @keep="(vaultId, pauseId) => onResolve(vaultId, pauseId, 'keep')"
      @ask-stop="askStop"
      @choose-cloud="onChooseCloud"
    />
    <EndSyncDialog
      v-if="pendingStop !== null"
      kind="stop"
      :name="pendingStop.name"
      @confirm="onConfirmStop"
      @cancel="cancelStop"
    />
    <RemoveFilesDialog
      v-if="pendingRemoval !== null"
      :name="pendingRemoval.name"
      @confirm="onConfirmRemove"
      @cancel="onCancelRemove"
    />
    <DeleteCloudCopyDialog
      v-if="pendingDelete !== null"
      :name="pendingDelete.name"
      @confirm="onConfirmDelete"
      @cancel="cancelDelete"
    />
  </IslandCard>
</template>
