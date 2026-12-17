<script setup lang="ts">
/**
 * The files whose title holds the query, then those at `textPaths`, whose text holds it, in a card above the bar, for a
 * view that lists none itself, and with a `newTitle` a row that makes a note called so, emitted as `create`.
 */
import { computed } from 'vue'
import { ListRow } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import { NewNoteRow } from '@/features/note-create'
import { findItems, getItemMeta } from '../../lib/home'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  files: readonly VaultFile[]
  query: string
  textPaths: readonly string[]
  downloading: string
  newTitle: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; create: [] }>()

/* --------------------------------- State ---------------------------------- */
const MARKS = { absent: WORDS.absentMeta, downloading: WORDS.downloading }
const RESULT_COUNT = 6

const found = computed(() =>
  findItems(props.files, props.query, props.textPaths).slice(0, RESULT_COUNT),
)

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onCreate(): void {
  emit('create')
}
</script>

<template>
  <section class="search-results card-numen" :aria-label="WORDS.results">
    <ListRow
      v-for="item in found"
      :key="item.path"
      :title="item.title"
      :meta="getItemMeta(item, MARKS, item.path === downloading)"
      :kind="item.kind"
      :is-absent="item.isAbsent"
      :absent-label="WORDS.absent"
      @open="onOpen(item.path)"
    />
    <NewNoteRow v-if="newTitle" :title="newTitle" @create="onCreate" />
    <p v-if="found.length === 0 && !newTitle" class="search-results__none">{{ WORDS.noMatch }}</p>
  </section>
</template>

<style scoped>
.search-results {
  box-sizing: border-box;
  max-block-size: 24rem;
  overflow-y: auto;
  padding: var(--numen-sheet-inset);
}

.search-results__none {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  min-block-size: var(--numen-sheet-row);
  margin: 0;
  padding: 0.5rem var(--numen-sheet-row-pad) 0.5rem var(--numen-sheet-text-start);
  color: var(--numen-hushed);
}
</style>
