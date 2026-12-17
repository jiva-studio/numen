<script setup lang="ts">
/** The files whose title holds the query, in a card above the bar, for a view that lists none itself. */
import { computed } from 'vue'
import { ListRow } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import { findItems, getItemMeta } from '../../lib/home'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  vaultName: string
  files: readonly VaultFile[]
  query: string
  downloading: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const MARKS = { absent: WORDS.absentMeta, downloading: WORDS.downloading }
const RESULT_COUNT = 6

const found = computed(() => findItems(props.files, props.query).slice(0, RESULT_COUNT))

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}
</script>

<template>
  <section class="search-results" :aria-label="WORDS.results">
    <ListRow
      v-for="item in found"
      :key="item.path"
      :title="item.title"
      :meta="getItemMeta(item, vaultName, MARKS, item.path === downloading)"
      :kind="item.kind"
      :is-absent="item.isAbsent"
      :absent-label="WORDS.absent"
      @open="onOpen(item.path)"
    />
    <p v-if="found.length === 0" class="search-results__none">{{ WORDS.noMatch }}</p>
  </section>
</template>

<style scoped>
.search-results {
  box-sizing: border-box;
  max-block-size: 24rem;
  overflow-y: auto;
  padding: 0.375rem 0.75rem;
  border: 1px solid var(--numen-rule);
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-raised);
  box-shadow: var(--numen-panel-shadow);
}

.search-results__none {
  margin: 0.75rem 0.875rem;
  color: var(--numen-hushed);
}
</style>
