<script setup lang="ts">
/** One change: when, which file, what it did, who made it, and its undo with what it answered. */
import { Button } from '@numen/ui'
import type { ChangeRow } from '../types'
import { WORDS as words } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  row: ChangeRow
  result: string
  isInRun: boolean
}>()

/* --------------------------------- Emits ---------------------------------- */
const emit = defineEmits<{ undo: [id: number] }>()

/* -------------------------------- Handlers -------------------------------- */
function onUndo() {
  emit('undo', props.row.id)
}
</script>

<template>
  <tr class="history-row" :class="{ 'history-row--in-run': isInRun }">
    <td class="history-row__time">{{ row.timeText }}</td>
    <td class="history-row__file">
      <span class="history-row__path">{{ row.path }}</span>
      <span v-if="row.pathBefore" class="history-row__before">
        {{ words.movedFrom(row.pathBefore) }}
      </span>
    </td>
    <td>{{ row.actionText }}</td>
    <td>{{ row.sourceText }}</td>
    <td class="history-row__undo">
      <span v-if="result" class="history-row__result" role="status">{{ result }}</span>
      <Button variant="ghost" size="small" @click="onUndo">{{ words.undo }}</Button>
    </td>
  </tr>
</template>
