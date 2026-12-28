<script setup lang="ts">
/** One change: when, which file, what it did, who made it, and its undo with what it answered. */
import { Button } from '@numen/ui'
import type { ChangeRow } from '../types'
import { t } from '../lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  row: ChangeRow
  result: string
  isInSet: boolean
}>()

/* --------------------------------- Emits ---------------------------------- */
const emit = defineEmits<{ undo: [id: number] }>()

/* -------------------------------- Handlers -------------------------------- */
function onUndo() {
  emit('undo', props.row.id)
}
</script>

<template>
  <tr class="history-row" :class="{ 'history-row--in-run': isInSet }">
    <td class="history-row__time">{{ row.timeText }}</td>
    <td class="history-row__file">
      <span class="history-row__path">{{ row.path }}</span>
      <span v-if="row.pathBefore" class="history-row__before">
        {{ t('change.movedFrom', { path: row.pathBefore }) }}
      </span>
    </td>
    <td>{{ row.actionText }}</td>
    <td>{{ row.sourceText }}</td>
    <td class="history-row__undo">
      <span v-if="result" class="history-row__result" role="status">{{ result }}</span>
      <Button variant="ghost" size="small" @click="onUndo">{{ t('undo.change') }}</Button>
    </td>
  </tr>
</template>
