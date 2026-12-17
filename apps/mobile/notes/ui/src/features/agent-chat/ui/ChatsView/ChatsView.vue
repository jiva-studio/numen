<script setup lang="ts">
/** The chats with the agent, the latest first: each by its title, when it was last spoken in, and its last words. */
import { getChatPreview, type Chat } from '../../lib/chat'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ chats: readonly Chat[] }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [id: string] }>()

/* -------------------------------- Handlers -------------------------------- */
function onOpen(id: string): void {
  emit('open', id)
}
</script>

<template>
  <div class="chats-view">
    <h1 class="chats-view__title">{{ WORDS.chats }}</h1>
    <div class="chats-view__list">
      <button
        v-for="chat in chats"
        :key="chat.id"
        type="button"
        class="chats-view__row"
        @click="onOpen(chat.id)"
      >
        <span class="chats-view__name">{{ chat.title }}</span>
        <span class="chats-view__when">{{ chat.when }}</span>
        <span class="chats-view__preview">{{ getChatPreview(chat) }}</span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.chats-view {
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 4rem 1.25rem calc(var(--numen-float-above) + 2rem);
}

.chats-view__title {
  margin: 0 0.25rem 1.5rem;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}

.chats-view__list {
  display: flex;
  flex-direction: column;
  border-block-start: 1px solid var(--numen-rule);
}

.chats-view__row {
  display: grid;
  grid-template-columns: 1fr auto;
  column-gap: 0.5rem;
  align-items: baseline;
  box-sizing: border-box;
  inline-size: 100%;
  min-block-size: 3.5rem;
  padding: 0.875rem 0.25rem;
  border: 0;
  border-block-end: 1px solid var(--numen-rule);
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-phone-text);
  text-align: start;
  cursor: pointer;
}

.chats-view__row:last-child {
  border-block-end: 0;
}

.chats-view__row:active {
  background: var(--numen-selection-match);
}

.chats-view__row:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}

.chats-view__name {
  min-inline-size: 0;
  overflow: hidden;
  font-weight: var(--numen-weight-semibold);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chats-view__when {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.chats-view__preview {
  display: block;
  grid-column: 1 / -1;
  overflow: hidden;
  margin-block-start: 0.25rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
