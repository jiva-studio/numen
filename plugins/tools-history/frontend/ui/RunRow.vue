<script setup lang="ts">
/** The row of an agent run over its changes, with the undo of the whole run and what it answered. */
import { Button } from '@numen/ui'
import type { HistoryItem } from '../types'
import { WORDS as words } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  item: Extract<HistoryItem, { kind: 'run' }>
  result: string
}>()

/* --------------------------------- Emits ---------------------------------- */
const emit = defineEmits<{ undo: [run: string] }>()

/* -------------------------------- Handlers -------------------------------- */
function onUndo() {
  emit('undo', props.item.run)
}
</script>

<template>
  <tr class="history-run">
    <td>{{ item.rows[0]?.timeText }}</td>
    <td colspan="3">{{ words.agentRun(item.rows.length) }}</td>
    <td class="history-row__undo">
      <span v-if="result" class="history-row__result" role="status">{{ result }}</span>
      <Button v-if="!item.isUndone" variant="outline" size="small" @click="onUndo">
        {{ words.undoRun }}
      </Button>
    </td>
  </tr>
</template>
