<script setup lang="ts">
/**
 * The list of devices currently reading a shared folder.
 */
import { Button } from '@numen/ui'
import { getShortFingerprint } from '../lib/fingerprint'
import type { SharePerson } from '../model/shareState'
import { SHARING_WORDS as words } from '../lib/sharingWords'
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

/* -------------------------------- Helpers --------------------------------- */
function getDevice(name: string, fingerprint: string): string {
  return words.deviceLabel(name, getShortFingerprint(fingerprint))
}
</script>

<template>
  <ul class="sync-card__list">
    <SyncRow
      v-for="person in people"
      :key="person.fingerprint"
      :name="getDevice(person.deviceName, person.fingerprint)"
    >
      <template #actions>
        <Button variant="ghost" size="small" :disabled="isBusy" @click="onRemove(person)">
          {{ words.removeAccess }}
        </Button>
      </template>
    </SyncRow>
  </ul>
</template>
