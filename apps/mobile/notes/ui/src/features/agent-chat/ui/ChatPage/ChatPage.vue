<script setup lang="ts">
/** A chat with the agent, opened over the views: its title at the top and its turns below, the latest last. */
import type { VaultFile } from '@/entities/file'
import type { Chat } from '../../lib/chat'
import ChatTurn from '../ChatTurn/ChatTurn.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ chat: Chat; files: readonly VaultFile[] }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; undo: [at: number] }>()

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onUndo(at: number): void {
  emit('undo', at)
}
</script>

<template>
  <div class="chat-page">
    <p class="chat-page__title">{{ chat.title }}</p>
    <div class="chat-page__turns">
      <ChatTurn
        v-for="(turn, at) in chat.turns"
        :key="at"
        :turn="turn"
        :files="files"
        @open="onOpen"
        @undo="onUndo(at)"
      />
    </div>
  </div>
</template>

<style scoped>
.chat-page {
  position: relative;
  block-size: 100%;
}

.chat-page__title {
  position: absolute;
  z-index: 1;
  inset-block-start: 0;
  inset-inline: 0;
  overflow: hidden;
  margin: 0;
  padding: 3.5rem 1.5rem 0.75rem;
  border-block-end: 1px solid var(--numen-rule);
  background: var(--numen-surface);
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chat-page__turns {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 6.5rem 1.5rem calc(var(--numen-float-above) + 3rem);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-loose);
}
</style>
