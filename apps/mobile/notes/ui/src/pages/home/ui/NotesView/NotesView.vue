<script setup lang="ts">
/**
 * The files of a vault under its name: the ones opened lately, then all of them by title. A query keeps the files
 * whose title holds it and hides the recent ones.
 */
import { computed } from 'vue'
import type { VaultFile } from '@/entities/file'
import { findItems, findRecent, getItemMeta } from '../../lib/home'
import { WORDS } from '../../words'
import FileRow from '../FileRow/FileRow.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  vaultName: string
  files: readonly VaultFile[]
  recent: readonly string[]
  query: string
  downloading: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; drop: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const MARKS = { absent: WORDS.absentMeta, downloading: WORDS.downloading }
const RECENT_COUNT = 4

const found = computed(() => findItems(props.files, props.query))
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

/* -------------------------------- Helpers --------------------------------- */
function getMeta(file: VaultFile): string {
  return getItemMeta(file, props.vaultName, MARKS, file.path === props.downloading)
}
</script>

<template>
  <div class="notes-view">
    <header class="notes-view__top">
      <h1 class="notes-view__title">{{ vaultName }}</h1>
    </header>
    <p v-if="found.length === 0" class="notes-view__none" data-testid="notes-empty">
      {{ emptyText }}
    </p>
    <section v-if="recentFiles.length > 0" class="notes-view__section" :aria-label="WORDS.recent">
      <h2 class="notes-view__heading">{{ WORDS.recent }}</h2>
      <FileRow
        v-for="file in recentFiles"
        :key="file.path"
        :file="file"
        :meta="getMeta(file)"
        @open="onOpen"
        @drop="onDrop"
      />
    </section>
    <section
      v-if="found.length > 0"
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
        @open="onOpen"
        @drop="onDrop"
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

.notes-view__top {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  justify-content: space-between;
  margin: 0 0.25rem 1.5rem;
}

.notes-view__title {
  min-inline-size: 0;
  overflow: hidden;
  margin: 0;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.notes-view__none {
  margin: 2.5rem 0.25rem;
  color: var(--numen-hushed);
}

.notes-view__section {
  display: flex;
  flex-direction: column;
  margin-block-end: 1.75rem;
}

.notes-view__heading {
  margin: 0 0.25rem 0.25rem;
  padding-block-end: 0.25rem;
  border-block-end: 1px solid var(--numen-rule);
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-semibold);
  letter-spacing: var(--numen-caps-tracking);
  text-transform: uppercase;
}
</style>
