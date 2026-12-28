<script setup lang="ts">
/** The row of a change set over its changes, with the undo of the whole set and what it answered. */
import { Button } from '@numen/ui'
import type { HistoryItem } from '../types'
import { t } from '../lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  item: Extract<HistoryItem, { kind: 'changeSet' }>
  result: string
}>()

/* --------------------------------- Emits ---------------------------------- */
const emit = defineEmits<{ undo: [changeSet: string] }>()

/* -------------------------------- Handlers -------------------------------- */
function onUndo() {
  emit('undo', props.item.changeSet)
}
</script>

<template>
  <tr class="history-set">
    <td>{{ item.rows[0]?.timeText }}</td>
    <td colspan="3">
      {{ t(item.isUndo ? 'changeSet.undo' : 'changeSet.agentRun', { count: item.rows.length }) }}
    </td>
    <td class="history-row__undo">
      <span v-if="result" class="history-row__result" role="status">{{ result }}</span>
      <Button v-if="!item.isUndone" variant="outline" size="small" @click="onUndo">
        {{ t(item.isUndo ? 'undo.change' : 'undo.run') }}
      </Button>
    </td>
  </tr>
</template>
