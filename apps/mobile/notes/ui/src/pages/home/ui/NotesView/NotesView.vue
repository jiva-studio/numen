<script setup lang="ts">
/**
 * The files of a vault: the ones opened lately, then all of them by title, with a note just made marked `fresh`. A
 * query ranks files by title and text, shows excerpts from the text matches, and hides the recent
 * ones, and with a `newTitle` offers a row that makes a note called so, emitted as `create`.
 */
import { computed } from 'vue'
import type { VaultFile } from '@/entities/file'
import { NewNoteRow } from '@/features/note-create'
import { findRecent, getItemMeta } from '../../lib/home'
import { useSearchRows } from '../../model/useSearchRows'
import { WORDS } from '../../words'
import FileRow from '../FileRow/FileRow.vue'
import type { NotesViewProps } from './NotesView.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<NotesViewProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; drop: [path: string]; create: [] }>()

/* --------------------------------- State ---------------------------------- */
const MARKS = { absent: WORDS.absentMeta, downloading: WORDS.downloading }
const RECENT_COUNT = 4

const found = useSearchRows(props)
const hasQuery = computed(() => props.query.trim() !== '')
const showCreate = computed(() => props.newTitle && (!props.isSearchPending || found.value.length))
const recentFiles = computed(() =>
  props.query.trim() ? [] : findRecent(props.files, props.recent).slice(0, RECENT_COUNT),
)
const emptyText = computed(() => (props.query.trim() ? WORDS.noMatch : WORDS.noFiles))

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onDrop(path: string): void {
  emit('drop', path)
}

function onCreate(): void {
  emit('create')
}

/* -------------------------------- Helpers --------------------------------- */
function getMeta(file: VaultFile): string {
  return getItemMeta(file, MARKS, file.path === props.downloading)
}
</script>

<template>
  <div class="notes-view">
    <p
      v-if="!isSearchPending && found.length === 0 && !showCreate"
      class="notes-view__none"
      data-testid="notes-empty"
    >
      {{ emptyText }}
    </p>
    <section v-if="recentFiles.length > 0" class="notes-view__section" :aria-label="WORDS.recent">
      <h2 class="notes-view__heading">{{ WORDS.recent }}</h2>
      <FileRow
        v-for="file in recentFiles"
        :key="file.path"
        :file="file"
        :meta="getMeta(file)"
        :is-fresh="file.path === fresh"
        @open="onOpen"
        @drop="onDrop"
      />
    </section>
    <section
      v-if="found.length > 0 || showCreate"
      class="notes-view__section"
      :aria-label="WORDS.notes"
      data-testid="note-list"
    >
      <h2 class="notes-view__heading">{{ WORDS.notes }}</h2>
      <TransitionGroup
        name="search-row"
        tag="div"
        class="search-row-list"
        :css="hasQuery"
        :appear="hasQuery"
      >
        <FileRow
          v-for="{ file, excerpt } in found"
          :key="`file:${file.path}`"
          class="search-match"
          :file="file"
          :meta="getMeta(file)"
          :excerpt="excerpt"
          :is-fresh="file.path === fresh"
          :is-search-result="hasQuery"
          @open="onOpen"
          @drop="onDrop"
        />
      </TransitionGroup>
      <div
        v-if="showCreate"
        class="search-create-footer"
        :class="{ 'search-create-footer--separated': found.length }"
      >
        <NewNoteRow class="search-create" :title="newTitle" @create="onCreate" />
      </div>
    </section>
  </div>
</template>

<style scoped src="../searchRows.css"></style>

<style scoped>
.notes-view {
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 4rem 1.25rem calc(var(--numen-float-above) + 2rem);
}

.notes-view__none {
  margin: 0;
  padding: 0.5rem var(--numen-sheet-row-pad) 0.5rem var(--numen-sheet-text-start);
  color: var(--numen-hushed);
}

.notes-view__section {
  display: flex;
  flex-direction: column;
  margin-block-end: 1.75rem;
}

.notes-view__heading {
  margin: 0;
  padding: 0.625rem 0.75rem 0.375rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-regular);
  letter-spacing: var(--numen-caps-tracking);
  text-transform: uppercase;
}
</style>
