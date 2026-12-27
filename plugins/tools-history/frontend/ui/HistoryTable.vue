<script setup lang="ts">
/** The table of changes, newest first, the changes of a change set under a row of the set. */
import type { HistoryItem } from '../types'
import { WORDS as words } from '../words'
import ChangeRow from './ChangeRow.vue'
import ChangeSetRow from './ChangeSetRow.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  items: readonly HistoryItem[]
  results: ReadonlyMap<string, string>
}>()

/* --------------------------------- Emits ---------------------------------- */
const emit = defineEmits<{
  undoChange: [id: number]
  undoChangeSet: [changeSet: string]
}>()

/* -------------------------------- Handlers -------------------------------- */
function onUndoChange(id: number) {
  emit('undoChange', id)
}

function onUndoChangeSet(changeSet: string) {
  emit('undoChangeSet', changeSet)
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
        <th scope="col" :aria-label="words.undo"></th>
      </tr>
    </thead>
    <tbody v-for="item in items" :key="item.key">
      <template v-if="item.kind === 'changeSet'">
        <ChangeSetRow :item="item" :result="results.get(item.key) ?? ''" @undo="onUndoChangeSet" />
        <ChangeRow
          v-for="row in item.rows"
          :key="row.id"
          :row="row"
          :result="results.get(`change:${row.id}`) ?? ''"
          is-in-set
          @undo="onUndoChange"
        />
      </template>
      <ChangeRow
        v-else
        :row="item.row"
        :result="results.get(item.key) ?? ''"
        :is-in-set="false"
        @undo="onUndoChange"
      />
    </tbody>
  </table>
</template>
