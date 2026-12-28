<script setup lang="ts">
/**
 * The list of synced and cloud vaults inside VaultsView, with row actions.
 */
import { Button, type MenuItem } from '@numen/ui'
import type { VaultRow as Row } from '../model/vaultRow'
import { t } from '../../lib/t'
import RowMenu from './RowMenu.vue'
import VaultRow from './VaultRow.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  rows: readonly Row[]
  stopItems: readonly MenuItem[]
  cloudItems: readonly MenuItem[]
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'ask-remove', vaultId: string, pauseId: string, name: string): void
  (event: 'keep', vaultId: string, pauseId: string): void
  (event: 'ask-stop', row: Row): void
  (event: 'choose-cloud', row: Row, action: string): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onAskRemove(row: Row): void {
  emit('ask-remove', row.id, row.pauseId, row.name)
}

function onKeep(row: Row): void {
  emit('keep', row.id, row.pauseId)
}

function onAskStop(row: Row): void {
  emit('ask-stop', row)
}

function onChooseCloud(row: Row, action: string): void {
  emit('choose-cloud', row, action)
}
</script>

<template>
  <ul class="sync-card__list">
    <VaultRow
      v-for="row in rows"
      :key="row.id"
      :name="row.name"
      :kind="row.kind"
      :status="row.status"
      :qualifier="row.qualifier"
      :facts="row.facts"
      :is-transferring="row.isTransferring"
      :progress="row.progress"
    >
      <template #actions>
        <Button v-if="row.canResolve" variant="outline" size="small" @click="onAskRemove(row)">
          {{ t('removeFiles.action') }}
        </Button>
        <Button v-if="row.canResolve" variant="ghost" size="small" @click="onKeep(row)">
          {{ t('removeFiles.keep') }}
        </Button>
        <RowMenu
          v-if="row.isSynced"
          :label="t('vaults.rowActions', { name: row.name })"
          :items="stopItems"
          @choose="onAskStop(row)"
        />
        <RowMenu
          v-else
          :label="t('vaults.rowActions', { name: row.name })"
          :items="cloudItems"
          @choose="onChooseCloud(row, $event)"
        />
      </template>
    </VaultRow>
  </ul>
</template>
