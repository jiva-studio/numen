<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { Plus, Settings, SlidersHorizontal } from '@lucide/vue'
import { ActionSheet, EmptyState, ListRow, TextField } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ChatListRow } from '../../lib/chatList'
import type { ChatTarget } from '../../lib/replyLinks'
import type { useChatArchive } from '../../model/useChatArchive'
import { useChatSearch } from '../../model/useChatSearch'
import { WORDS } from '../../words'
import ChatActions from './ChatActions.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  chats: readonly ChatListRow[]
  archive?: ReturnType<typeof useChatArchive>
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [id: string]
  target: [target: ChatTarget]
  'new-chat': []
  settings: []
}>()

/* --------------------------------- State ---------------------------------- */
const { query, term, rows, pending, error } = useChatSearch(props)
const isOptionsOpen = shallowRef(false)
const sorts = [
  { id: 'lastMessageAt', text: WORDS.byMessage },
  { id: 'lastModifiedAt', text: WORDS.byChange },
]
const footActions = [{ id: 'settings', text: WORDS.chatSettings, icon: Settings }]
const selected = shallowRef<ChatListRow>()
const failure = computed(() => term.value ? error.value : props.archive?.catalogue.error.value?.message)

/* -------------------------------- Handlers -------------------------------- */
function onChoose(id: string): void {
  if (!props.archive) return
  if (id === 'lastMessageAt' || id === 'lastModifiedAt') {
    runInBackground(props.archive.catalogue.load({ sort: id, order: 'desc' }), reportFailure)
  }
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
      <button v-if="archive" type="button" :aria-label="WORDS.chatOptions" @click="isOptionsOpen = true">
        <SlidersHorizontal :size="19" aria-hidden="true" />
      </button>
      <button type="button" class="chats-view__new" :aria-label="WORDS.newChat" @click="emit('new-chat')">
        <Plus :size="20" aria-hidden="true" />
      </button>
    </header>
    <TextField v-model="query" is-search :label="WORDS.searchChats" :placeholder="WORDS.searchChats" />
    <ActionSheet
      v-if="archive"
      v-model:open="isOptionsOpen"
      :title="WORDS.sort"
      :items="sorts"
      :current="archive.catalogue.order.value.sort"
      :foot-actions="footActions"
      :cancel-label="WORDS.cancel"
      @act="onChoose"
      @foot="emit('settings')"
    />
    <div class="chats-view__list" :aria-busy="pending" aria-live="polite">
      <EmptyState v-if="failure" :title="failure" />
      <button v-if="failure && !term" type="button" @click="archive?.catalogue.load()">{{ WORDS.retry }}</button>
      <ListRow
        v-for="row in rows"
        :key="row.target.chatId + '/' + (row.target.messageId ?? '')"
        class="chats-view__result"
        :has-leading-icon="false"
        :title="row.title"
        :excerpt="row.excerpt"
        is-search-result
        @open="emit('target', row.target)"
      />
        <EmptyState v-if="term && !pending && !failure && !rows.length" :title="WORDS.noMatches" />
        <button
          v-for="chat in term ? [] : chats"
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
        <button v-if="!term && archive?.catalogue.page.value?.nextCursor" type="button" @click="archive.catalogue.loadMore()">
          {{ WORDS.loadMore }}
        </button>
        <EmptyState v-if="!term && archive?.catalogue.page.value && !chats.length && !failure" :title="WORDS.noChats" />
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

.chats-view__header {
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

.chats-view__header button,
.chats-view__list > button {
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

.chats-view__list {
  margin-block-start: 1rem;
}

.chats-view__result {
  padding-inline: 0.75rem;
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
