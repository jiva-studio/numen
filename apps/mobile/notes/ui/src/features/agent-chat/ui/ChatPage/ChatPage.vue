<script setup lang="ts">
/**
 * A chat with the agent, opened over the views: its title at the top, and its turns, which scroll under the title, the
 * latest last. While the agent answers in this chat, its reply grows under the turns with the step it runs now. A tap
 * on Undo is emitted as `undo` with the run of the reply. The turns end above the foot of the screen, which is
 * `footHeight` pixels high.
 */
import { useTemplateRef } from 'vue'
import { Spinner, useWholeViewport } from '@numen/ui'
import type { ChatPageProps } from './ChatPage.types'
import { WORDS } from '../../words'
import { useEndScroll } from '../../model/useEndScroll'
import ChatTurn from '../ChatTurn/ChatTurn.vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<ChatPageProps>(),
  { live: null, footHeight: 0 },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [path: string]
  'follow-chat': [href: string]
  earlier: []
  later: []
  undo: [run: string]
}>()

/* --------------------------------- State ---------------------------------- */
const turns = useTemplateRef<HTMLElement>('turns')
const { viewport: headerSize } = useWholeViewport(useTemplateRef<HTMLElement>('header'))

useEndScroll(turns, () => props.footHeight, {
  getTarget: () => props.target,
  getTurns: () => props.chat.turns,
  getHeaderHeight: () => headerSize.value.height,
  getRow: (id) => turns.value?.querySelector<HTMLElement>(`[data-message-id="${id}"]`) ?? undefined,
})

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onUndo(run: string | undefined): void {
  if (run) emit('undo', run)
}
</script>

<template>
  <div class="chat-page">
    <div ref="header" class="chat-page__head">
      <h1 class="chat-page__title">{{ chat.title }}</h1>
    </div>
    <div ref="turns" class="chat-page__turns" :style="{ '--foot': `${footHeight}px` }">
      <button v-if="hasEarlier" class="chat-page__earlier" type="button" @click="emit('earlier')">
        {{ WORDS.earlier }}
      </button>
      <ChatTurn
        v-for="(turn, at) in chat.turns"
        :key="turn.messageId ?? at"
        :data-message-id="turn.messageId"
        :aria-current="target?.messageId && target.messageId === turn.messageId ? 'true' : undefined"
        tabindex="-1"
        :turn="turn"
        :files="files"
        @open="onOpen"
        @follow-chat="emit('follow-chat', $event)"
        @undo="onUndo(turn.run)"
      />
      <button v-if="hasLater" class="chat-page__earlier" type="button" @click="emit('later')">
        {{ WORDS.later }}
      </button>
      <p v-if="live?.isRunning" class="chat-page__step">
        <Spinner />
        <span>{{ live.step }}</span>
      </p>
      <ChatTurn
        v-if="live?.text"
        :turn="{ isMine: false, text: live.text }"
        :files="files"
        :is-arriving="live.isRunning"
        @open="onOpen"
        @follow-chat="emit('follow-chat', $event)"
      />
    </div>
  </div>
</template>

<style scoped>
.chat-page {
  position: relative;
  block-size: 100%;
}

/* The turns scroll under the title and fade out there. */
.chat-page__head {
  position: absolute;
  z-index: 1;
  inset-block-start: 0;
  inset-inline: 0;
  padding: 3rem 1.5rem 2rem;
  background: linear-gradient(var(--numen-surface) 60%, transparent);
  pointer-events: none;
}

.chat-page__title {
  overflow: hidden;
  margin: 0;
  padding: 0.5rem 0;
  font-size: var(--numen-phone-text);
  font-weight: var(--numen-weight-semibold);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chat-page__earlier {
  border: 0;
  background: none;
  color: var(--numen-ink);
  font: inherit;
  pointer-events: auto;
  cursor: pointer;
}

.chat-page__turns {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 6.5rem 1.5rem calc(var(--foot) + 1.25rem);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-loose);
}

.chat-page__step {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin: 0;
  color: var(--numen-hushed);
  font-size: 0.9375rem;
}
</style>
