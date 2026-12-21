<script setup lang="ts">
/** The table of changes, newest first, the changes of an agent run under a row of the run. */
import type { HistoryItem } from '../types'
import { WORDS as words } from '../words'
import ChangeRow from './ChangeRow.vue'
import RunRow from './RunRow.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  items: readonly HistoryItem[]
  results: ReadonlyMap<string, string>
}>()

/* --------------------------------- Emits ---------------------------------- */
const emit = defineEmits<{
  undoChange: [id: number]
  undoRun: [run: string]
}>()

/* -------------------------------- Handlers -------------------------------- */
function onUndoChange(id: number) {
  emit('undoChange', id)
}

function onUndoRun(run: string) {
  emit('undoRun', run)
}
</script>

<template>
  <table class="history-table">
    <thead>
      <tr>
        <th scope="col">{{ words.columnTime }}</th>
        <th scope="col">{{ words.columnFile }}</th>
        <th scope="col">{{ words.columnAction }}</th>
        <th scope="col">{{ words.columnSource }}</th>
        <th scope="col"><span class="history-table__hidden">{{ words.undo }}</span></th>
      </tr>
    </thead>
    <tbody v-for="item in items" :key="item.key">
      <template v-if="item.kind === 'run'">
        <RunRow :item="item" :result="results.get(item.key) ?? ''" @undo="onUndoRun" />
        <ChangeRow
          v-for="row in item.rows"
          :key="row.id"
          :row="row"
          :result="results.get(`change:${row.id}`) ?? ''"
          is-in-run
          @undo="onUndoChange"
        />
      </template>
      <ChangeRow
        v-else
        :row="item.row"
        :result="results.get(item.key) ?? ''"
        :is-in-run="false"
        @undo="onUndoChange"
      />
    </tbody>
  </table>
</template>
