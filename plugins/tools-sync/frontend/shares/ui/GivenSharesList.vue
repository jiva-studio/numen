<script setup lang="ts">
/**
 * Folders shared by this identity.
 */
import type { MenuItem } from '@numen/ui'
import type { DeviceRow, GivenRow } from '../model/shares'
import { SHARING_WORDS as words } from '../lib/sharingWords'
import GivenShareItem from './GivenShareItem.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  rows: readonly GivenRow[]
  items: readonly MenuItem[]
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'stop', row: GivenRow): void
  (event: 'remove', row: GivenRow, device: DeviceRow): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onStop(row: GivenRow): void {
  emit('stop', row)
}

function onRemove(row: GivenRow, device: DeviceRow): void {
  emit('remove', row, device)
}
</script>

<template>
  <ul class="sync-card__list" :aria-label="words.sharedByYou">
    <li v-for="row in rows" :key="`${row.vaultId}/${row.folder}`">
      <GivenShareItem :row="row" :items="items" @stop="onStop" @remove="onRemove" />
    </li>
  </ul>
</template>
