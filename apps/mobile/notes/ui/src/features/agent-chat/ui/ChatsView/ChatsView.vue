<script setup lang="ts">
/** The chats of a vault by day of the last message, or the matches of the query in the bar. */
import { computed, useTemplateRef } from 'vue'
import { MessagesSquare } from '@lucide/vue'
import { EmptyState, ListRow, ViewHeader } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { ChatDay, ChatListRow, getChatMatches } from '../../lib/chatList'
import type { ChatTarget } from '../../lib/replyLinks'
import type { useChatArchive } from '../../model/useChatArchive'
import { useChatListLoading } from '../../model/useChatListLoading'
import NoChats from './NoChats.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  days: readonly ChatDay[]
  archive: ReturnType<typeof useChatArchive>
  query: string
  matches: ReturnType<typeof getChatMatches>
  isSearchPending?: boolean | undefined
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [id: string]
  target: [target: ChatTarget]
  'new-chat': []
  menu: [row: ChatListRow]
}>()

/* --------------------------------- State ---------------------------------- */
const term = computed(() => props.query.trim())
const rows = computed(() => (term.value ? props.matches : []))
const { check: onScroll } = useChatListLoading(
  useTemplateRef<HTMLElement>('scroller'),
  () => props.archive,
  term,
)
const failure = computed(() =>
  term.value ? undefined : props.archive.catalogue.error.value?.message,
)
const isListEmpty = computed(
  () => !rows.value.length && (Boolean(term.value) || !props.days.length),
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
    <ViewHeader
      class="chats-view__header"
      :title="t('chat.chats')"
      :new-label="t('chat.newChat')"
      @new="emit('new-chat')"
    />
    <div
      class="chats-view__list"
      :class="{ 'chats-view__list--empty': isListEmpty }"
      :aria-busy="isSearchPending && term !== ''"
      aria-live="polite"
    >
      <EmptyState class="chats-view__note" v-if="failure" :title="failure" />
      <button v-if="failure" type="button" class="chats-view__retry" @click="archive.catalogue.load()">
        {{ t('chat.retry') }}
      </button>
      <ListRow
        v-for="row in rows"
        :key="row.target.chatId + '/' + (row.target.messageId ?? '')"
        class="chats-view__result"
        :icon="MessagesSquare"
        :title="row.title"
        :excerpt="row.excerpt"
        is-search-result
        @open="emit('target', row.target)"
      />
      <EmptyState
        class="chats-view__note"
        v-if="term && !isSearchPending && !rows.length"
        :title="t('common.noMatches')"
      />
      <section
        v-for="day in term ? [] : days"
        :key="day.start"
        class="chats-view__day"
        :aria-label="day.name"
      >
        <h2 class="chats-view__day-name">{{ day.name }}</h2>
        <ListRow
          v-for="chat in day.rows"
          :key="chat.id"
          class="chats-view__row"
          :title="chat.title"
          :icon="MessagesSquare"
          @open="onOpen(chat.id)"
          @contextmenu.prevent="onMenu(chat)"
          @keydown.shift.f10.prevent="onMenu(chat)"
        />
      </section>
      <NoChats
        v-if="!term && archive.catalogue.page.value && !days.length && !failure"
        class="chats-view__note"
        @new-chat="emit('new-chat')"
      />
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
  padding: 2.5rem 0.5rem calc(var(--numen-float-above) + 2rem);
}

.chats-view__header {
  margin-block-end: 1.25rem;
  padding-inline: 0.75rem;
}

.chats-view__retry {
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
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

.chats-view__list {
  display: flex;
  flex-direction: column;
}

.chats-view__day {
  display: flex;
  flex: none;
  flex-direction: column;
  margin-block-end: 1.25rem;
}

.chats-view__day-name {
  margin: 0;
  padding: 0.5rem var(--numen-sheet-row-pad) 0.25rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-semibold);
}

.chats-view__row {
  --list-row-height: var(--numen-phone-list-row);
  --list-row-icon: var(--numen-phone-list-icon);
}
</style>
