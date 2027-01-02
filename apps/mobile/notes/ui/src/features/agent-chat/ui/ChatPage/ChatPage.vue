<script setup lang="ts">
/**
 * A chat with the agent, opened over the views: its title at the top, and its turns, which scroll under the title, the
 * latest last. While the agent answers in this chat, its reply grows under the turns, with the step it runs now under the reply. A tap
 * on Undo is emitted as `undo` with the run of the reply. The turns end above the foot of the screen, which is
 * `footHeight` pixels high. A tap on an icon under a reply is emitted as `reply-icon` with the turn.
 * Scrolled near an end of the turns with more of the chat past it, the page emits `earlier` or `later`.
 */
import { shallowRef, useTemplateRef, watch } from 'vue'
import { Spinner, useWholeViewport } from '@numen/ui'
import { t } from '@/shared/lib/t'
import type { ChatTurn as Turn } from '../../lib/chat'
import type { ReplyIcon } from '../../lib/replyIcons'
import type { ChatPageProps } from './ChatPage.types'
import { useEdgeLoading } from '../../model/useEdgeLoading'
import { useEndScroll } from '../../model/useEndScroll'
import ChatTurn from '../ChatTurn/ChatTurn.vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<ChatPageProps>(), {
  live: null,
  footHeight: 0,
  notePaths: () => new Map(),
  marks: () => new Map(),
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [path: string]
  'follow-chat': [href: string]
  earlier: []
  later: []
  undo: [run: string]
  'reply-icon': [icon: ReplyIcon, turn: Turn]
}>()

/* --------------------------------- State ---------------------------------- */
const turns = useTemplateRef<HTMLElement>('turns')
const { viewport: headerSize } = useWholeViewport(useTemplateRef<HTMLElement>('header'))

// The message the chat was opened at is held in view until the person touches the turns.
const isTouched = shallowRef(false)
useEndScroll(turns, () => props.footHeight, {
  getTarget: () => (isTouched.value ? undefined : props.target),
  getTurns: () => props.chat.turns,
  getHeaderHeight: () => headerSize.value.height,
  getLive: () => props.live,
  getRow: (id) => turns.value?.querySelector<HTMLElement>(`[data-message-id="${id}"]`) ?? undefined,
})

const { check: onScroll } = useEdgeLoading(turns, {
  start: {
    getKey: () => (props.hasEarlier ? props.chat.turns.at(0)?.messageId : undefined),
    load: () => emit('earlier'),
  },
  end: {
    getKey: () => (props.hasLater ? props.chat.turns.at(-1)?.messageId : undefined),
    load: () => emit('later'),
  },
})

/* --------------------------------- Hooks ---------------------------------- */
watch(
  () => props.target,
  () => (isTouched.value = false),
)

/* -------------------------------- Handlers -------------------------------- */
function onTouch(): void {
  isTouched.value = true
}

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
      <h1 class="chat-page__title">{{ chat.title || t('chat.newChat') }}</h1>
    </div>
    <div
      ref="turns"
      class="chat-page__turns"
      :style="{ '--foot': `${footHeight}px` }"
      @scroll.passive="onScroll"
      @pointerdown="onTouch"
      @wheel.passive="onTouch"
    >
      <ChatTurn
        v-for="(turn, at) in chat.turns"
        :key="turn.messageId ?? at"
        :data-message-id="turn.messageId"
        :aria-current="
          target?.messageId && target.messageId === turn.messageId ? 'true' : undefined
        "
        tabindex="-1"
        :turn="turn"
        :files="files"
        :note-paths="notePaths"
        :marks="marks.get(turn.messageId ?? '')"
        @open="onOpen"
        @follow-chat="emit('follow-chat', $event)"
        @reply-icon="emit('reply-icon', $event, turn)"
        @undo="onUndo(turn.run)"
      />
      <ChatTurn
        v-if="live?.text"
        :turn="{ isMine: false, text: live.text }"
        :files="files"
        :note-paths="notePaths"
        :is-arriving="live.isRunning"
        @open="onOpen"
        @follow-chat="emit('follow-chat', $event)"
      />
      <p v-if="live?.isRunning" class="chat-page__step">
        <Spinner />
        <span>{{ live.step }}</span>
      </p>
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
