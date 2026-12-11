<script setup lang="ts">
/**
 * One synced vault row inside the sync indicator popover, with deletion-resolution actions.
 */
import { Button } from '@numen/ui'
import type { VaultRow as Row } from '../model/vaultRow'
import { WORDS as words } from '../../words'
import VaultRow from './VaultRow.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  row: Row
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'ask-remove', row: Row): void
  (event: 'keep', row: Row): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onAskRemove(): void {
  emit('ask-remove', props.row)
}

function onKeep(): void {
  emit('keep', props.row)
}
</script>

<template>
  <VaultRow
    :name="row.name"
    :kind="row.kind"
    :status="row.status"
    :qualifier="row.qualifier"
    :facts="row.facts"
    :is-transferring="row.isTransferring"
    :progress="row.progress"
  >
    <template v-if="row.canResolve" #actions>
      <Button variant="outline" size="small" @click="onAskRemove">
        {{ words.removeFiles }}
      </Button>
      <Button variant="ghost" size="small" @click="onKeep">
        {{ words.keepFiles }}
      </Button>
    </template>
  </VaultRow>
</template>
