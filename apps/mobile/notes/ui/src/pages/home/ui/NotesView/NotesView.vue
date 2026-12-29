<script setup lang="ts">
/**
 * The files of a vault: the ones opened lately, then all of them by title, with a note just made marked `fresh`. A
 * query ranks files by title and text, shows excerpts from the text matches, and hides the recent
 * ones, and with a `newTitle` offers a row that makes a note called so, emitted as `create`. A vault with no files,
 * once listed, says so and offers to make the first note, emitted as `new-note`; a query that finds nothing says so
 * quietly.
 */
import { computed } from 'vue'
import { Inbox } from '@lucide/vue'
import { EmptyState } from '@numen/mobile-ui'
import type { SearchScope, VaultFile } from '@/entities/file'
import type { ChatTarget } from '@/features/agent-chat'
import SearchGroups from '../SearchResults/SearchGroups.vue'
import { NewNoteRow } from '@/features/note-create'
import { t } from '@/shared/lib/t'
import { findRecent, getItemMeta } from '../../lib/home'
import { useSearchRows } from '../../model/useSearchRows'
import FileRow from '../FileRow/FileRow.vue'
import type { NotesViewProps } from './NotesView.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<NotesViewProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [path: string]
  drop: [path: string]
  create: []
  'new-note': []
  scope: [scope: SearchScope]
  target: [target: ChatTarget]
  scroll: [offset: number]
}>()

/* --------------------------------- State ---------------------------------- */
const marks = computed(() => ({ absent: t('home.absentMeta'), downloading: t('home.downloading') }))
const RECENT_COUNT = 4

const { found, scope, scopes } = useSearchRows(props)
const hasQuery = computed(() => props.query.trim() !== '')
const showCreate = computed(
  () =>
    scope.value !== 'chats' &&
    scope.value !== 'files' &&
    props.newTitle &&
    (!props.isSearchPending || found.value.length),
)
const recentFiles = computed(() =>
  props.query.trim() ? [] : findRecent(props.files, props.recent).slice(0, RECENT_COUNT),
)
const isVaultEmpty = computed(() => !props.isListing && props.files.length === 0 && !hasQuery.value)
const isNoMatch = computed(
  () =>
    hasQuery.value &&
    !props.isSearchPending &&
    found.value.length === 0 &&
    !props.groups?.chats.length &&
    !showCreate.value,
)

/* -------------------------------- Handlers -------------------------------- */
function onScroll(offset: number): void {
  if (hasQuery.value) emit('scroll', offset)
}

function onOpen(path: string): void {
  emit('open', path)
}

function onDrop(path: string): void {
  emit('drop', path)
}

function onCreate(): void {
  emit('create')
}

function onNewNote(): void {
  emit('new-note')
}

/* -------------------------------- Helpers --------------------------------- */
function getMeta(file: VaultFile): string {
  return getItemMeta(file, marks.value, file.path === props.downloading)
}
</script>

<template>
  <SearchGroups
    class="notes-view"
    :class="{ 'notes-view--empty': isVaultEmpty }"
    :scope="scope"
    :scopes="scopes"
    :groups="hasQuery ? groups : undefined"
    @scroll="onScroll"
    @scope="emit('scope', $event)"
    @target="emit('target', $event)"
  >
    <EmptyState
      v-if="isVaultEmpty"
      :title="t('home.emptyTitle')"
      :hint="t('home.emptyHint')"
      :action-label="t('home.emptyCreate')"
      data-testid="notes-empty"
      @act="onNewNote"
    >
      <template #icon><Inbox /></template>
    </EmptyState>
    <EmptyState v-else-if="isNoMatch" :title="t('common.noMatches')" data-testid="notes-no-match" />
    <section
      v-if="recentFiles.length > 0"
      class="notes-view__section"
      :aria-label="t('home.recent')"
    >
      <div class="notes-view__bar">
        <h2 class="notes-view__heading">{{ t('home.recent') }}</h2>
        <component :is="action.component" v-for="action in recentActions" :key="action.key" />
      </div>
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
      :aria-label="t('home.notes')"
      data-testid="note-list"
    >
      <h2 class="notes-view__heading">{{ t('home.notes') }}</h2>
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
  </SearchGroups>
</template>

<style scoped src="../searchRows.css"></style>

<style scoped>
.notes-view {
  box-sizing: border-box;
  block-size: 100%;
  touch-action: pan-y;
  padding: 4rem 1.25rem calc(var(--numen-float-above) + 2rem);
}

/* Plex draws its empty state in the middle of the whole screen, so the notes draw theirs there too. */
.notes-view--empty {
  padding-block: 0;
}

.notes-view__section {
  display: flex;
  flex-direction: column;
  margin-block-end: 1.75rem;
}

.notes-view__bar {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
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
