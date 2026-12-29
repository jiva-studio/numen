<script setup lang="ts">
/**
 * The files of a vault under the title of the view, with a button that makes a note: the ones opened lately, then all
 * of them by title, with a note just made marked `fresh`. A query ranks files by title and text, shows excerpts from
 * the text matches, and hides the recent ones, and with a `newTitle` offers a row that makes a note called so, emitted
 * as `create`; one that finds nothing says so quietly. A vault with no files, once listed, says so and offers to make
 * the first one. Both buttons that make a note are emitted as `new-note`.
 */
import { computed } from 'vue'
import { Inbox } from '@lucide/vue'
import { EmptyState, GroupHeading, ViewHeader } from '@numen/mobile-ui'
import { getDateLocale, getNow } from '@numen/ui'
import type { SearchScope, VaultFile } from '@/entities/file'
import type { ChatTarget } from '@/features/agent-chat'
import SearchGroups from '../SearchResults/SearchGroups.vue'
import { NewNoteButton } from '@/features/note-create'
import { t } from '@/shared/lib/t'
import { formatFileDate } from '../../lib/fileDate'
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
  hasQuery.value ? [] : findRecent(props.files, props.recent).slice(0, RECENT_COUNT),
)
/* The buttons beside the recent files stand beside all of them while none is recent. */
const listActions = computed(() =>
  hasQuery.value || recentFiles.value.length > 0 ? [] : props.recentActions,
)
const listTitle = computed(() => (hasQuery.value ? t('home.notes') : t('home.allNotes')))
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
/** What a row says beside its title: a search result its quiet line, any other file its folder and when it was changed. */
function getRowWords(file: VaultFile): { meta?: string; detail?: string; when?: string } {
  const isDownloading = file.path === props.downloading
  if (hasQuery.value) return { meta: getItemMeta(file, marks.value, isDownloading) }
  if (isDownloading) return { when: marks.value.downloading }
  const { folder, modifiedUnixMs } = file
  const when = modifiedUnixMs ? formatFileDate(modifiedUnixMs, getNow(), getDateLocale()) : ''
  return { detail: folder, when }
}
</script>

<template>
  <SearchGroups
    class="notes-view"
    :class="{ 'notes-view--search': hasQuery }"
    :scope="scope"
    :scopes="scopes"
    :groups="hasQuery ? groups : undefined"
    @scroll="onScroll"
    @scope="emit('scope', $event)"
    @target="emit('target', $event)"
  >
    <ViewHeader
      v-if="!hasQuery"
      class="notes-view__header"
      :title="t('home.notes')"
      :new-label="t('home.emptyCreate')"
      @new="onNewNote"
    />
    <EmptyState
      v-if="isVaultEmpty"
      class="notes-view__empty"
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
        <GroupHeading class="notes-view__heading" :title="t('home.recent')" />
        <component :is="action.component" v-for="action in recentActions" :key="action.key" />
      </div>
      <FileRow
        v-for="file in recentFiles"
        :key="file.path"
        :file="file"
        v-bind="getRowWords(file)"
        :is-fresh="file.path === fresh"
        @open="onOpen"
        @drop="onDrop"
      />
    </section>
    <section
      v-if="found.length > 0 || showCreate"
      class="notes-view__section"
      :aria-label="listTitle"
      data-testid="note-list"
    >
      <div class="notes-view__bar">
        <GroupHeading class="notes-view__heading" :title="listTitle" />
        <component :is="action.component" v-for="action in listActions" :key="action.key" />
      </div>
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
          v-bind="getRowWords(file)"
          :excerpt="excerpt"
          :is-fresh="file.path === fresh"
          :is-search-result="hasQuery"
          @open="onOpen"
          @drop="onDrop"
        />
      </TransitionGroup>
      <NewNoteButton
        v-if="showCreate"
        class="search-create"
        :class="{ 'search-create--separated': found.length }"
        :title="newTitle"
        @create="onCreate"
      />
    </section>
  </SearchGroups>
</template>

<style scoped src="../searchRows.css"></style>

<style scoped>
.notes-view {
  box-sizing: border-box;
  block-size: 100%;
  touch-action: pan-y;
  padding: 2.5rem 0.5rem calc(var(--numen-float-above) + 2rem);
}

.notes-view--search {
  padding-inline: 1.25rem;
}

.notes-view__header {
  margin-block-end: 1.25rem;
  padding-inline: 0.75rem;
}

.notes-view__empty {
  flex: 1;
  min-block-size: 0;
}

/* The icon of a row takes no more than its width, so it starts where the headings do. */
.notes-view:not(.notes-view--search) .notes-view__section {
  --numen-sheet-lead: var(--numen-phone-list-icon);
  --numen-sheet-row: var(--numen-phone-list-row);
}

.notes-view__section {
  display: flex;
  flex-direction: column;
  margin-block-end: 1.25rem;
}

.notes-view__bar {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}

.notes-view__heading {
  margin: 0;
  padding: 0.5rem 0.75rem 0.25rem;
}
</style>
