<script setup lang="ts">
/**
 * A chat with the agent, opened over the views: its title at the top, and its turns, which scroll under the title, the
 * latest last. While the agent answers in this chat, its reply grows under the turns with the step it runs now. A tap
 * on the title is emitted as `choose-model`, and one on Undo as `undo` with the run of the reply. The turns end above
 * the foot of the screen, which is `footHeight` pixels high.
 */
import { computed, useTemplateRef } from 'vue'
import { ChevronDown } from '@lucide/vue'
import { Spinner } from '@numen/ui'
import type { VaultFile } from '@/entities/file'
import type { Chat, LiveTurn } from '../../lib/chat'
import { useEndScroll } from '../../model/useEndScroll'
import { WORDS } from '../../words'
import ChatTurn from '../ChatTurn/ChatTurn.vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    chat: Chat
    files: readonly VaultFile[]
    live?: LiveTurn | null
    modelTitle?: string
    footHeight?: number
  }>(),
  { live: null, modelTitle: '', footHeight: 0 },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: [path: string]
  undo: [run: string]
  'choose-model': []
}>()

/* --------------------------------- State ---------------------------------- */
const turns = useTemplateRef<HTMLElement>('turns')
const titleLabel = computed(() => {
  const model = props.modelTitle ? `${WORDS.model}: ${props.modelTitle}` : WORDS.model
  return `${props.chat.title}, ${model}`
})

useEndScroll(turns, () => props.footHeight)

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onUndo(run: string | undefined): void {
  if (run) emit('undo', run)
}

function onChooseModel(): void {
  emit('choose-model')
}
</script>

<template>
  <div class="chat-page">
    <div class="chat-page__head">
      <button
        type="button"
        class="chat-page__title"
        :aria-label="titleLabel"
        @click="onChooseModel"
      >
        <span class="chat-page__name">{{ chat.title }}</span>
        <ChevronDown class="chat-page__more" :size="18" aria-hidden="true" />
      </button>
    </div>
    <div ref="turns" class="chat-page__turns" :style="{ '--foot': `${footHeight}px` }">
      <ChatTurn
        v-for="(turn, at) in chat.turns"
        :key="at"
        :turn="turn"
        :files="files"
        @open="onOpen"
        @undo="onUndo(turn.run)"
      />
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
  display: flex;
  gap: 0.25rem;
  align-items: center;
  max-inline-size: 100%;
  padding: 0.5rem 0;
  border: 0;
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-phone-text);
  font-weight: var(--numen-weight-semibold);
  text-align: start;
  pointer-events: auto;
  cursor: pointer;
}

.chat-page__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chat-page__more {
  flex: none;
  color: var(--numen-hushed);
}

.chat-page__title:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  border-radius: var(--numen-radius);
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
