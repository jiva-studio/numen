<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { ListFilter, Plus, SlidersHorizontal } from '@lucide/vue'
import { TextField } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ChatListRow, ChatSearch, ChatSort, SearchMode } from '../../lib/chatList'
import type { ChatTarget } from '../../lib/replyLinks'
import type { useChatArchive } from '../../model/useChatArchive'
import { useChatSearch } from '../../model/useChatSearch'
import { WORDS } from '../../words'
import ChatActions from './ChatActions.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  chats: readonly ChatListRow[]
  archive?: ReturnType<typeof useChatArchive>
  search?: ChatSearch
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [id: string]
  target: [target: ChatTarget]
  'new-chat': []
  settings: []
}>()

/* --------------------------------- State ---------------------------------- */
const { query, mode, term, rows, pending, error } = useChatSearch(props.search)
const modes: readonly { id: SearchMode; label: string }[] = [
  { id: 'both', label: WORDS.all },
  { id: 'words', label: WORDS.words },
  { id: 'meaning', label: WORDS.meaning },
]
const selected = shallowRef<ChatListRow>()
const failure = computed(() => term.value ? error.value : props.archive?.catalogue.error.value?.message)

/* -------------------------------- Handlers -------------------------------- */
function onSort(event: Event): void {
  if (!props.archive || !(event.target instanceof HTMLSelectElement)) return
  const sort: ChatSort = event.target.value === 'lastModifiedAt' ? 'lastModifiedAt' : 'lastMessageAt'
  runInBackground(props.archive.catalogue.load({ sort, order: 'desc' }), reportFailure)
}

function onOpen(id: string): void {
  emit('open', id)
}

function onMenu(row: ChatListRow): void {
  if (props.archive) selected.value = row
}
</script>

<template>
  <div class="chats-view">
    <header class="chats-view__header">
      <h1 class="chats-view__title">{{ WORDS.chats }}</h1>
      <button v-if="archive" type="button" :aria-label="WORDS.chatSettings" @click="emit('settings')">
        <SlidersHorizontal :size="19" aria-hidden="true" />
      </button>
      <button type="button" class="chats-view__new" :aria-label="WORDS.newChat" @click="emit('new-chat')">
        <Plus :size="20" aria-hidden="true" />
      </button>
    </header>
    <template v-if="archive">
      <TextField v-model="query" is-search :label="WORDS.searchChats" :placeholder="WORDS.searchChats" />
      <div v-if="term" class="chats-view__filter">
        <button
          v-for="choice in modes"
          :key="choice.id"
          type="button"
          :aria-pressed="choice.id === mode"
          @click="mode = choice.id"
        >
          {{ choice.label }}
        </button>
      </div>
      <label v-else class="chats-view__filter">
        <ListFilter :size="17" aria-hidden="true" />
        <select :value="archive.catalogue.order.value.sort" :aria-label="WORDS.sort" @change="onSort">
          <option value="lastMessageAt">{{ WORDS.byMessage }}</option>
          <option value="lastModifiedAt">{{ WORDS.byChange }}</option>
        </select>
      </label>
    </template>
    <div class="chats-view__list" :aria-busy="pending" aria-live="polite">
      <p v-if="failure" role="alert">{{ failure }}</p>
      <button v-if="failure && !term" type="button" @click="archive?.catalogue.load()">{{ WORDS.retry }}</button>
      <template v-if="term">
        <button
          v-for="row in rows"
          :key="row.target.chatId + '/' + (row.target.messageId ?? '')"
          type="button"
          class="chats-view__row"
          @click="emit('target', row.target)"
        >
          <span class="chats-view__name">{{ row.title }}</span>
          <span class="chats-view__when">{{ row.when }}</span>
          <span>{{ row.excerpt }}</span>
        </button>
        <p v-if="!pending && !failure && !rows.length">{{ WORDS.noMatches }}</p>
      </template>
      <template v-else>
        <button
          v-for="chat in chats"
          :key="chat.id"
          type="button"
          class="chats-view__row"
          @click="onOpen(chat.id)"
          @contextmenu.prevent="onMenu(chat)"
          @keydown.shift.f10.prevent="onMenu(chat)"
        >
          <span class="chats-view__name">{{ chat.title }}</span>
          <span class="chats-view__when">{{ chat.when }}</span>
        </button>
        <button v-if="archive?.catalogue.page.value?.nextCursor" type="button" @click="archive.catalogue.loadMore()">
          {{ WORDS.loadMore }}
        </button>
        <p v-if="archive?.catalogue.page.value && !chats.length && !failure">{{ WORDS.noChats }}</p>
      </template>
    </div>
    <ChatActions v-if="selected && archive" :row="selected" :archive="archive" @close="selected = undefined" />
  </div>
</template>

<style scoped>
.chats-view {
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  touch-action: pan-y;
  padding: 2.5rem 1.25rem calc(var(--numen-float-above) + 2rem);
}

.chats-view__header,
.chats-view__filter {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.chats-view__header {
  margin-block-end: 1.25rem;
}

.chats-view__title {
  flex: 1;
  margin: 0;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}

.chats-view button,
.chats-view select {
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
}

.chats-view__header button {
  display: grid;
  place-items: center;
  inline-size: 2.25rem;
  block-size: 2.25rem;
}

.chats-view button.chats-view__new {
  background: var(--numen-accent);
  color: var(--numen-accent-ink);
}

.chats-view__filter {
  min-block-size: 3.5rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.chats-view__filter button[aria-pressed='true'] {
  background: var(--numen-selection-match);
  color: var(--numen-ink);
}

.chats-view__list,
.chats-view__row {
  display: flex;
  flex-direction: column;
}

.chats-view__row {
  gap: 0.25rem;
  padding: 0.875rem 0.75rem;
  font-size: var(--numen-phone-text);
  text-align: start;
}

.chats-view__row:active {
  background: var(--numen-selection-match);
}

.chats-view__row:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.chats-view__name {
  overflow: hidden;
  font-weight: var(--numen-weight-semibold);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chats-view__when {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
