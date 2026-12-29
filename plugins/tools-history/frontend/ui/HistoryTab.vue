<script setup lang="ts">
/**
 * The History tab: the vault and the filter above, the table of changes, and the button that
 * loads older ones.
 */
import { useTemplateRef } from 'vue'
import { Button, Select } from '@numen/ui'
import type { HistoryView } from '../model/history'
import { useKeptPlace } from '../model/useKeptPlace'
import { t } from '../lib/t'
import HistoryTable from './HistoryTable.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  state: HistoryView
}>()

/* --------------------------------- State ---------------------------------- */
const body = useTemplateRef<HTMLElement>('body')

useKeptPlace(body, () => props.state.changes.items.value)

/* -------------------------------- Handlers -------------------------------- */
function onSearchInput(event: Event) {
  const target = event.target as HTMLInputElement | null
  props.state.filter.setSearch(target?.value ?? '')
}

function onLoadMore() {
  props.state.changes.loadMore()
}

function onUndoChange(id: number) {
  props.state.undo.undoChange(id)
}

function onUndoChangeSet(changeSet: string) {
  props.state.undo.undoChangeSet(changeSet)
}
</script>

<template>
  <div class="history-tab">
    <header class="history-tab__toolbar">
      <Select
        v-if="state.vaults.choices.value.length > 1"
        class="history-tab__vault"
        :model-value="state.vaults.selected.value"
        :choices="state.vaults.choices.value"
        :name="t('filter.vault')"
        :search-name="t('filter.searchVaults')"
        :empty-text="t('filter.noChoices')"
        @update:model-value="state.vaults.select"
      />
      <Select
        class="history-tab__source"
        :model-value="state.filter.source.value"
        :choices="state.filter.choices.value"
        :name="t('filter.source')"
        :search-name="t('filter.searchSources')"
        :empty-text="t('filter.noChoices')"
        @update:model-value="state.filter.setSource"
      />
      <input
        type="search"
        class="history-tab__search"
        :value="state.filter.search.value"
        :placeholder="t('filter.placeholder')"
        :aria-label="t('filter.search')"
        @input="onSearchInput"
      />
    </header>

    <p v-if="state.changes.phase.value === 'unavailable'" class="history-tab__notice">
      {{ t('history.unavailable') }}
    </p>
    <p v-else-if="state.changes.phase.value === 'loading'" class="history-tab__notice">
      {{ t('history.loading') }}
    </p>
    <p v-else-if="state.changes.phase.value === 'failed'" class="history-tab__notice" role="alert">
      {{ state.changes.failure.value }}
    </p>
    <p v-else-if="state.changes.items.value.length === 0" class="history-tab__notice">
      {{ t('history.empty') }}
    </p>
    <div v-else ref="body" class="history-tab__body">
      <HistoryTable
        :items="state.changes.items.value"
        :results="state.undo.results.value"
        @undo-change="onUndoChange"
        @undo-change-set="onUndoChangeSet"
      />
      <Button
        v-if="state.changes.hasMore.value"
        class="history-tab__more"
        variant="outline"
        size="small"
        @click="onLoadMore"
      >
        {{ t('history.loadMore') }}
      </Button>
    </div>
  </div>
</template>
