<script setup lang="ts">
/**
 * Ranked title and text results with excerpts in a card above the bar, for a
 * view that lists none itself, and with a `newTitle` a row that makes a note called so, emitted as `create`.
 */
import { computed } from 'vue'
import { ListRow } from '@numen/mobile-ui'
import type { TextSearchHits, VaultFile } from '@/entities/file'
import { NewNoteRow } from '@/features/note-create'
import { getItemMeta } from '../../lib/home'
import { useSearchRows } from '../../model/useSearchRows'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  files: readonly VaultFile[]
  query: string
  textHits: TextSearchHits
  isSearchPending?: boolean
  downloading: string
  newTitle: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; create: [] }>()

/* --------------------------------- State ---------------------------------- */
const MARKS = { absent: WORDS.absentMeta, downloading: WORDS.downloading }
const TITLE_COUNT = 6

const found = useSearchRows(props, TITLE_COUNT)
const isShown = computed<boolean>((wasShown) =>
  Boolean(wasShown || found.value.length || !props.isSearchPending),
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
  <section v-if="isShown" class="search-results card-numen" :aria-label="WORDS.results">
    <TransitionGroup name="search-row" tag="div" class="search-row-list" appear>
      <ListRow
        v-for="{ file: item, excerpt } in found"
        :key="`file:${item.path}`"
        class="search-match"
        :title="item.title"
        :meta="getItemMeta(item, MARKS, item.path === downloading)"
        :excerpt="excerpt"
        :kind="item.kind"
        :is-absent="item.isAbsent"
        :absent-label="WORDS.absent"
        is-search-result
        @open="onOpen(item.path)"
      />
    </TransitionGroup>
    <div
      v-if="newTitle"
      class="search-create-footer"
      :class="{ 'search-create-footer--separated': found.length }"
    >
      <NewNoteRow class="search-create" :title="newTitle" @create="onCreate" />
    </div>
    <p v-if="!isSearchPending && found.length === 0 && !newTitle" class="search-results__none">
      {{ WORDS.noMatch }}
    </p>
  </section>
</template>

<style scoped src="../searchRows.css"></style>

<style scoped>
.search-results {
  box-sizing: border-box;
  max-block-size: 24rem;
  overflow-y: auto;
  padding: 0.35rem 0.55rem;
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
