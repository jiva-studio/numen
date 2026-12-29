<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { MessagesSquare, Plus, SlidersHorizontal } from '@lucide/vue'
import { EmptyState, ListRow, TextField } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { ChatListRow } from '../../lib/chatList'
import type { ChatTarget } from '../../lib/replyLinks'
import type { useChatArchive } from '../../model/useChatArchive'
import { useChatListLoading } from '../../model/useChatListLoading'
import { useChatSearch } from '../../model/useChatSearch'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  chats: readonly ChatListRow[]
  archive: ReturnType<typeof useChatArchive>
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [id: string]
  target: [target: ChatTarget]
  'new-chat': []
  options: []
  menu: [row: ChatListRow]
}>()

/* --------------------------------- State ---------------------------------- */
const { query, term, rows, pending, error } = useChatSearch(props)
const { check: onScroll } = useChatListLoading(
  useTemplateRef<HTMLElement>('scroller'),
  () => props.archive,
  term,
)
const failure = computed(() =>
  term.value ? error.value : props.archive.catalogue.error.value?.message,
)
const hasControls = computed(() => props.chats.length > 0 || Boolean(term.value))
const isListEmpty = computed(
  () => !rows.value.length && (Boolean(term.value) || !props.chats.length),
)

/* -------------------------------- Handlers -------------------------------- */
function onOpen(id: string): void {
  emit('open', id)
}

function onMenu(row: ChatListRow): void {
  emit('menu', row)
}
</script>

<template>
  <div ref="scroller" class="chats-view" @scroll.passive="onScroll">
    <header class="chats-view__header">
      <h1 class="chats-view__title">{{ t('chat.chats') }}</h1>
      <button
        v-if="hasControls"
        type="button"
        :aria-label="t('chat.chatOptions')"
        @click="emit('options')"
      >
        <SlidersHorizontal :size="19" aria-hidden="true" />
      </button>
      <button
        type="button"
        class="chats-view__new"
        :aria-label="t('chat.newChat')"
        @click="emit('new-chat')"
      >
        <Plus :size="20" aria-hidden="true" />
      </button>
    </header>
    <TextField
      v-if="hasControls"
      v-model="query"
      is-search
      :label="t('chat.searchChats')"
      :placeholder="t('chat.searchChats')"
    />
    <div
      class="chats-view__list"
      :class="{ 'chats-view__list--empty': isListEmpty }"
      :aria-busy="pending"
      aria-live="polite"
    >
      <EmptyState class="chats-view__note" v-if="failure" :title="failure" />
      <button v-if="failure && !term" type="button" @click="archive.catalogue.load()">
        {{ t('chat.retry') }}
      </button>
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
      <EmptyState
        class="chats-view__note"
        v-if="term && !pending && !failure && !rows.length"
        :title="t('common.noMatches')"
      />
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
      <EmptyState
        class="chats-view__note"
        v-if="!term && archive.catalogue.page.value && !chats.length && !failure"
        :title="t('chat.noChats')"
        :hint="t('chat.noChatsHint')"
        :action-label="t('chat.newChat')"
        @act="emit('new-chat')"
      >
        <template #icon><MessagesSquare /></template>
      </EmptyState>
    </div>
  </div>
</template>

<style scoped>
.chats-view {
  display: flex;
  flex-direction: column;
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

/* With no chat to list, the message of the list is centred in the space left on the screen. */
.chats-view__list--empty {
  flex: 1;
  justify-content: center;
}

/* A message of the list takes the height of its words, with rows or a button beside it. */
.chats-view__list > .chats-view__note {
  min-block-size: 0;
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
