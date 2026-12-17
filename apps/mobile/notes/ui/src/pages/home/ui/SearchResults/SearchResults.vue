<script setup lang="ts">
/**
 * The files whose title holds the query, in a card above the bar, for a view that lists none itself, and a row that
 * makes a note called after the query, emitted as `create`, unless a file already has that title. With a focus `from`,
 * the row makes the note a child of it and three buttons make it its parent, its child or a jump.
 */
import { computed } from 'vue'
import { ArrowDown, ArrowLeft, ArrowUp } from '@lucide/vue'
import { ListRow } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import type { NoteRole } from '@/entities/note'
import { findItems, getItemMeta, getNewTitle, type NoteLink } from '../../lib/home'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  files: readonly VaultFile[]
  query: string
  downloading: string
  from?: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; create: [title: string, link: NoteLink | null] }>()

/* --------------------------------- State ---------------------------------- */
const MARKS = { absent: WORDS.absentMeta, downloading: WORDS.downloading }
const RESULT_COUNT = 6
const ROLES = [
  { role: 'parent', icon: ArrowUp, label: WORDS.asParent },
  { role: 'child', icon: ArrowDown, label: WORDS.asChild },
  { role: 'jump', icon: ArrowLeft, label: WORDS.asJump },
] as const

const found = computed(() => findItems(props.files, props.query).slice(0, RESULT_COUNT))
const newTitle = computed(() => getNewTitle(props.files, props.query))

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onCreate(role: NoteRole = 'child'): void {
  emit('create', newTitle.value, props.from ? { from: props.from, role } : null)
}
</script>

<template>
  <div class="search-results">
    <section
      v-if="found.length > 0 || !newTitle || !from"
      class="search-results__card card-numen"
      :aria-label="WORDS.results"
    >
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
      <ListRow
        v-if="newTitle && !from"
        :title="`${WORDS.createNote} “${newTitle}”`"
        kind="create"
        :absent-label="WORDS.absent"
        data-testid="create-note"
        @open="onCreate()"
      />
      <p v-if="found.length === 0 && !newTitle" class="search-results__none">{{ WORDS.noMatch }}</p>
    </section>
    <section
      v-if="newTitle && from"
      class="search-results__card search-results__create card-numen"
      :aria-label="WORDS.newNote"
      data-testid="create-note"
    >
      <p class="search-results__caption">{{ WORDS.newNote }} “{{ newTitle }}”</p>
      <button
        v-for="one in ROLES"
        :key="one.role"
        type="button"
        class="sheet-button-numen"
        :data-testid="`create-${one.role}`"
        @click="onCreate(one.role)"
      >
        <component :is="one.icon" :size="18" aria-hidden="true" />
        {{ one.label }}
      </button>
    </section>
  </div>
</template>

<style scoped>
.search-results {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.search-results__card {
  box-sizing: border-box;
  max-block-size: 24rem;
  overflow-y: auto;
  padding: var(--numen-sheet-inset);
}

.search-results__caption {
  flex-basis: 100%;
  margin: 0;
  padding: 0.5rem 0.75rem;
  overflow: hidden;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.search-results__create {
  display: flex;
  flex-wrap: wrap;
  gap: var(--numen-sheet-inset);
}

.search-results__none {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  min-block-size: var(--numen-sheet-row);
  margin: 0;
  padding: 0.5rem 0.75rem 0.5rem calc(0.75rem + var(--numen-sheet-lead) + 0.75rem);
  color: var(--numen-hushed);
}
</style>
