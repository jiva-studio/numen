<script setup lang="ts">
/**
 * The files of a vault under its name: the ones opened lately, then all of them by title. A query keeps the files
 * whose title holds it and hides the recent ones, and offers to make a note called after it, emitted as `create`, unless
 * a file already has that title.
 */
import { computed } from 'vue'
import { ListRow } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import { findItems, findRecent, getItemMeta, getNewTitle } from '../../lib/home'
import { WORDS } from '../../words'
import FileRow from '../FileRow/FileRow.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  files: readonly VaultFile[]
  recent: readonly string[]
  fresh: string
  query: string
  downloading: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; drop: [path: string]; create: [title: string] }>()

/* --------------------------------- State ---------------------------------- */
const MARKS = { absent: WORDS.absentMeta, downloading: WORDS.downloading }
const RECENT_COUNT = 4

const found = computed(() => findItems(props.files, props.query))
const recentFiles = computed(() =>
  props.query.trim() ? [] : findRecent(props.files, props.recent).slice(0, RECENT_COUNT),
)
const newTitle = computed(() => getNewTitle(props.files, props.query))
const emptyText = computed(() => (props.query.trim() ? WORDS.noMatch : WORDS.noFiles))

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onDrop(path: string): void {
  emit('drop', path)
}

/* -------------------------------- Helpers --------------------------------- */
function getMeta(file: VaultFile): string {
  return getItemMeta(file, MARKS, file.path === props.downloading)
}
</script>

<template>
  <div class="notes-view">
    <p v-if="found.length === 0 && !newTitle" class="notes-view__none" data-testid="notes-empty">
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
      v-if="found.length > 0 || newTitle"
      class="notes-view__section"
      :aria-label="WORDS.notes"
      data-testid="note-list"
    >
      <h2 class="notes-view__heading">{{ WORDS.notes }}</h2>
      <FileRow
        v-for="file in found"
        :key="file.path"
        :file="file"
        :meta="getMeta(file)"
        :is-fresh="file.path === fresh"
        @open="onOpen"
        @drop="onDrop"
      />
      <ListRow
        v-if="newTitle"
        :title="`${WORDS.createNote} “${newTitle}”`"
        kind="create"
        :absent-label="WORDS.absent"
        data-testid="create-note"
        @open="emit('create', newTitle)"
      />
    </section>
  </div>
</template>

<style scoped>
.notes-view {
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 4rem 1.25rem calc(var(--numen-float-above) + 2rem);
}

.notes-view__none {
  margin: 0;
  padding: 0.5rem 0.75rem 0.5rem calc(0.75rem + var(--numen-sheet-lead) + 0.75rem);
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
