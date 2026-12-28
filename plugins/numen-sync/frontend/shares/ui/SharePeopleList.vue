<script setup lang="ts">
/**
 * The list of devices currently reading a shared folder.
 */
import { Button } from '@numen/ui'
import { getDeviceLabel } from '../lib/fingerprint'
import type { SharePerson } from '../model/shareState'
import { t } from '../../lib/t'
import SyncRow from './SyncRow.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  people: readonly SharePerson[]
  isBusy: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'remove', person: SharePerson): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onRemove(person: SharePerson): void {
  emit('remove', person)
}
</script>

<template>
  <ul class="sync-card__list">
    <SyncRow
      v-for="person in people"
      :key="person.fingerprint"
      :name="getDeviceLabel(person.deviceName, person.fingerprint)"
    >
      <template #actions>
        <Button variant="ghost" size="small" :disabled="isBusy" @click="onRemove(person)">
          {{ t('shares.removeAccess') }}
        </Button>
      </template>
    </SyncRow>
  </ul>
</template>
