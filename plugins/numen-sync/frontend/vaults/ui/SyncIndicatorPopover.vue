<script setup lang="ts">
/**
 * Popover body listing the current unsynced vault (if any) and every synced vault.
 */
import { Tooltip, useTooltip } from '@numen/ui'
import type { VaultRow as Row } from '../model/vaultRow'
import { t } from '../../lib/t'
import SyncIndicatorRow from './SyncIndicatorRow.vue'
import UnsyncedVaultRow from './UnsyncedVaultRow.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  rows: readonly Row[]
  unsyncedName: string | null
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'close'): void
  (event: 'sync'): void
  (event: 'ask-remove', row: Row): void
  (event: 'keep', row: Row): void
}>()

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()

/* -------------------------------- Handlers -------------------------------- */
function onClose(): void {
  emit('close')
}

function onSync(): void {
  emit('sync')
}

function onAskRemove(row: Row): void {
  emit('ask-remove', row)
}

function onKeep(row: Row): void {
  emit('keep', row)
}
</script>

<template>
  <div class="sync-indicator__popover">
    <div class="sync-indicator__header">
      <span class="sync-indicator__title">{{ t('vaults.title') }}</span>
      <button
        type="button"
        class="sync-indicator__close-btn"
        :aria-label="t('vaults.close')"
        @mouseenter="tip.open($event, t('vaults.close'))"
        @mouseleave="tip.close"
        @focus="tip.open($event, t('vaults.close'))"
        @blur="tip.close"
        @click="onClose"
      >
        ✕
      </button>
    </div>
    <div class="sync-indicator__body">
      <p v-if="rows.length === 0 && unsyncedName === null" class="sync-indicator__empty">
        {{ t('vaults.none') }}
      </p>
      <ul v-else class="sync-card__list">
        <UnsyncedVaultRow v-if="unsyncedName !== null" :name="unsyncedName" @sync="onSync" />
        <SyncIndicatorRow
          v-for="row in rows"
          :key="row.id"
          :row="row"
          @ask-remove="onAskRemove"
          @keep="onKeep"
        />
      </ul>
    </div>
    <Teleport to="body">
      <Tooltip v-if="tip.at.value && tip.text.value" :id="tip.id" :at="tip.at.value">
        {{ tip.text.value }}
      </Tooltip>
    </Teleport>
  </div>
</template>
