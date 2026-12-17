<script setup lang="ts">
/**
 * One turn of a chat: the person's message in a bubble, or the agent's reply as plain text. A reply that did
 * something says what, with Open and Undo; a reply that groups notes lists each group under its name.
 */
import { ListRow, MessageBubble, ReplyText } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import type { ChatTurn } from '../../lib/chat'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ turn: ChatTurn; files: readonly VaultFile[] }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string]; undo: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string | undefined): void {
  if (path) emit('open', path)
}

function onUndo(): void {
  emit('undo')
}

/* -------------------------------- Helpers --------------------------------- */
function getTitle(path: string): string {
  return props.files.find((item) => item.path === path)?.title ?? ''
}
</script>

<template>
  <MessageBubble v-if="turn.isMine">{{ turn.text }}</MessageBubble>
  <ReplyText
    v-else
    :text="turn.text"
    :action="turn.action ?? ''"
    :is-undone="turn.isUndone ?? false"
    :open-label="WORDS.openNote"
    :undo-label="WORDS.undo"
    :undone-label="WORDS.undone"
    @open="onOpen(turn.path)"
    @undo="onUndo"
  >
    <section
      v-for="group in turn.groups ?? []"
      :key="group.name"
      class="chat-turn__group"
      :aria-label="group.name"
    >
      <h3 class="chat-turn__name">{{ group.name }}</h3>
      <ListRow
        v-for="path in group.paths"
        :key="path"
        :title="getTitle(path)"
        :absent-label="WORDS.absent"
        @open="onOpen(path)"
      />
    </section>
  </ReplyText>
</template>

<style scoped>
.chat-turn__group {
  display: flex;
  flex-direction: column;
}

.chat-turn__name {
  margin: 0.5rem 0 0.25rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-semibold);
  letter-spacing: var(--numen-caps-tracking);
  text-transform: uppercase;
}
</style>
