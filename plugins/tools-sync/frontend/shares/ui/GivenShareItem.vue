<script setup lang="ts">
/**
 * One folder shared by this identity, with its reader devices.
 */
import { Button, type MenuItem } from '@numen/ui'
import type { DeviceRow, GivenRow } from '../model/shares'
import { SHARING_WORDS } from '../lib/sharingWords'
import { WORDS } from '../../words'
import ShareRowMenu from './ShareRowMenu.vue'
import SyncRow from './SyncRow.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  row: GivenRow
  items: readonly MenuItem[]
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'stop', row: GivenRow): void
  (event: 'remove', row: GivenRow, device: DeviceRow): void
}>()

/* --------------------------------- State ---------------------------------- */
const words = { ...WORDS, ...SHARING_WORDS }

/* -------------------------------- Handlers -------------------------------- */
function onStop(): void {
  emit('stop', props.row)
}

function onRemove(device: DeviceRow): void {
  emit('remove', props.row, device)
}
</script>

<template>
  <ul class="sync-card__list">
    <SyncRow :name="row.folder">
      <span class="sync-row__detail">
        {{ row.isCreating ? words.preparingShare : words.readOnly }}
      </span>
      <template #actions>
        <ShareRowMenu :label="words.rowActions(row.folder)" :items="items" @choose="onStop" />
      </template>
    </SyncRow>
    <SyncRow v-for="device in row.devices" :key="device.fingerprint" :name="device.name">
      <template #actions>
        <Button variant="ghost" size="small" @click="onRemove(device)">
          {{ words.removeAccess }}
        </Button>
      </template>
    </SyncRow>
  </ul>
  <p v-if="row.devices.length === 0" class="sync-row__detail">{{ words.noDevices }}</p>
</template>
