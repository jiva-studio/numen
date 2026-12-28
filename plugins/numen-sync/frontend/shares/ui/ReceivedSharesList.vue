<script setup lang="ts">
/**
 * Folders shared with this identity by other people.
 */
import type { MenuItem } from '@numen/ui'
import type { ReceivedRow } from '../model/shares'
import { t } from '../../lib/t'
import ShareRowMenu from './ShareRowMenu.vue'
import SyncRow from './SyncRow.vue'
import SyncStatus from './SyncStatus.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  rows: readonly ReceivedRow[]
  items: readonly MenuItem[]
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'leave', row: ReceivedRow): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onLeave(row: ReceivedRow): void {
  emit('leave', row)
}
</script>

<template>
  <ul class="sync-card__list" :aria-label="t('shares.received')">
    <SyncRow v-for="row in rows" :key="row.vaultId" :name="row.name">
      <SyncStatus :text="row.stateLabel" :tone="row.tone" />
      <span class="sync-row__detail">
        {{ t('shares.readOnly') }} · {{ t('shares.owner', { fingerprint: row.ownerShort }) }}
      </span>
      <template #actions>
        <ShareRowMenu
          :label="t('vaults.rowActions', { name: row.name })"
          :items="items"
          @choose="onLeave(row)"
        />
      </template>
    </SyncRow>
  </ul>
</template>
