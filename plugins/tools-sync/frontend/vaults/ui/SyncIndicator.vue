<script setup lang="ts">
/**
 * The title bar item of Numen Sync: the badge with the state of all vaults, and the popover that lists
 * every synced vault with its state and, while it syncs, its progress; a vault whose removals wait for an answer offers
 * Remove the files, asked first, and Keep the files. While Numen Sync is chosen and the vault
 * the window shows does not sync, the item says "Not syncing" in place of the badge, and the popover lists that vault
 * first with "Click to start syncing": a click on it asks to sync the vault, and the vault then shows as the others.
 */
import { computed, shallowRef } from 'vue'
import { Popover } from '@numen/ui'
import type { DeletionsChoice } from '../api/vaults'
import type { SyncState } from '../model/sync'
import type { VaultRow as Row } from '../model/vaultRow'
import { WORDS as words } from '../../words'
import RemoveFilesDialog from './RemoveFilesDialog.vue'
import SyncBadge from './SyncBadge.vue'
import SyncIndicatorPopover from './SyncIndicatorPopover.vue'
import UnsyncedBadge from './UnsyncedBadge.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ state: SyncState }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'sync'): void
  (event: 'resolve', vaultId: string, pauseId: string, choice: DeletionsChoice): void
}>()

/* --------------------------------- State ---------------------------------- */
const pendingRemoval = shallowRef<Row | null>(null)
const unsynced = computed(() => props.state.currentVault.unsynced.value)
const isShown = computed(() => unsynced.value !== null || props.state.phase.value !== 'hidden')

/* -------------------------------- Handlers -------------------------------- */
function onConfirmRemove(): void {
  const row = pendingRemoval.value
  pendingRemoval.value = null
  if (row !== null) emit('resolve', row.id, row.pauseId, 'remove')
}

function onAskRemove(row: Row): void {
  pendingRemoval.value = row
}

function onKeep(row: Row): void {
  emit('resolve', row.id, row.pauseId, 'keep')
}
</script>

<template>
  <span class="sync-indicator-group">
    <Popover
      v-if="isShown"
      class="sync-indicator"
      trigger-class="sync-indicator__trigger"
      :title="words.vaultsTitle"
    >
      <template #trigger>
        <UnsyncedBadge v-if="unsynced !== null" />
        <SyncBadge v-else :phase="props.state.phase.value" :reason="props.state.reason.value" />
      </template>
      <template #default="{ close }">
        <SyncIndicatorPopover
          :rows="props.state.rows.value"
          :unsynced-name="unsynced?.name ?? null"
          @close="close"
          @sync="emit('sync')"
          @ask-remove="onAskRemove"
          @keep="onKeep"
        />
      </template>
    </Popover>
    <RemoveFilesDialog
      v-if="pendingRemoval !== null"
      :name="pendingRemoval.name"
      @confirm="onConfirmRemove"
      @cancel="pendingRemoval = null"
    />
  </span>
</template>
