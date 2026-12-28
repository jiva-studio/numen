<script setup lang="ts">
/**
 * The card "Synced vaults" of the plugin's settings: the vaults of this device that sync, each with a calm
 * status in words. It only reads: a vault gets in the list from the file tree. A device with no identity does not use
 * Numen Sync, so the card is not drawn there. A device with no vault is asked to create one first.
 */
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Cloud, FolderPlus, TriangleAlert } from '@lucide/vue'
import { Button, EmptyBlock, getCurrentDate, IslandCard, type MenuItem } from '@numen/ui'
import { getErrorMessage } from '../../api/failure'
import type { VaultRow as CloudRow } from '../model/vaultRow'
import { useVaults } from '../model/vaults'
import { t } from '../../lib/t'
import DeleteCloudCopyDialog from './DeleteCloudCopyDialog.vue'
import EndSyncDialog from './EndSyncDialog.vue'
import RemoveFilesDialog from './RemoveFilesDialog.vue'
import VaultRowSkeleton from './VaultRowSkeleton.vue'
import VaultsList from './VaultsList.vue'
import type { VaultsViewProps } from './VaultsView.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<VaultsViewProps>()

/* --------------------------------- State ---------------------------------- */
const model = useVaults({
  client: props.client,
  now: props.now ?? getCurrentDate,
  knownRowCount: props.knownRowCount,
  store: props.store,
  hasVault: props.hasVault,
})
const {
  status,
  error,
  cloudProblem,
  hasIdentity,
  hasVault: hasLocalVault,
  rows,
  skeletonRows,
  pendingStop,
  pendingDelete,
} = model.state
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
const stopItems = computed<readonly MenuItem[]>(() => [
  { id: 'stop', text: t('stop.action'), group: 'danger' },
])
const cloudItems = computed<readonly MenuItem[]>(() => [
  ...(props.getVault === undefined ? [] : [{ id: 'sync', text: t('cloud.syncToDevice') }]),
  { id: 'delete', text: t('deleteCopy.action'), group: 'danger' },
])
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
    :title="t('vaults.title')"
    :aria-label="t('vaults.title')"
  >
    <ul v-if="status === 'loading'" class="sync-card__list" aria-busy="true">
      <VaultRowSkeleton v-for="index in skeletonRows" :key="index" />
    </ul>
    <EmptyBlock
      v-else-if="status === 'error'"
      role="alert"
      :icon="TriangleAlert"
      :title="t('vaults.loadFailedTitle')"
      :text="error === '' ? t('vaults.loadFailed') : error"
    >
      <Button variant="ghost" size="small" @click="onRetry">{{ t('vaults.tryAgain') }}</Button>
    </EmptyBlock>
    <EmptyBlock
      v-else-if="!hasLocalVault"
      :icon="FolderPlus"
      :title="t('vaults.noLocal')"
      :text="t('vaults.noLocalText')"
    >
      <Button v-if="createVault !== undefined" size="small" @click="createVault">
        {{ t('vaults.create') }}
      </Button>
    </EmptyBlock>
    <EmptyBlock v-else-if="problem !== ''" role="alert" :icon="TriangleAlert" :title="problem">
      <Button variant="ghost" size="small" @click="onRetry">{{ t('vaults.tryAgain') }}</Button>
    </EmptyBlock>
    <EmptyBlock
      v-else-if="rows.length === 0"
      :icon="Cloud"
      :title="t('vaults.none')"
      :text="t('vaults.noneText')"
    />
    <VaultsList
      v-else
      :rows="rows"
      :stop-items="stopItems"
      :cloud-items="cloudItems"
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
