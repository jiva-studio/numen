<script setup lang="ts">
/**
 * A chat with the agent, opened over the views: its title at the top with the model the agent answers with, and its
 * turns below, the latest last. While the agent answers in this chat, its reply grows under the turns with the step
 * it runs now. A tap on the model is emitted as `choose-model`, and one on Undo as `undo` with the run of the reply.
 */
import { ChevronLeft } from '@lucide/vue'
import { Spinner } from '@numen/ui'
import type { VaultFile } from '@/entities/file'
import type { Chat, LiveTurn } from '../../lib/chat'
import { WORDS } from '../../words'
import ChatTurn from '../ChatTurn/ChatTurn.vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{
    chat: Chat
    files: readonly VaultFile[]
    live?: LiveTurn | null
    modelTitle?: string
  }>(),
  { live: null, modelTitle: '' },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  back: []
  open: [path: string]
  undo: [run: string]
  'choose-model': []
}>()

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string): void {
  emit('open', path)
}

function onUndo(run: string | undefined): void {
  if (run) emit('undo', run)
}

function onBack(): void {
  emit('back')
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
        class="chat-page__back"
        :aria-label="WORDS.back"
        data-testid="back"
        @click="onBack"
      >
        <ChevronLeft :size="24" aria-hidden="true" />
      </button>
      <p class="chat-page__title">{{ chat.title }}</p>
      <button
        type="button"
        class="chat-page__model"
        :aria-label="modelTitle ? `${WORDS.model}: ${modelTitle}` : WORDS.model"
        @click="onChooseModel"
      >
        {{ modelTitle || WORDS.model }}
      </button>
    </div>
    <div class="chat-page__turns">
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

.chat-page__head {
  position: absolute;
  z-index: 1;
  inset-block-start: 0;
  inset-inline: 0;
  display: flex;
  align-items: center;
  gap: 0.25rem;
  padding: 3.5rem 1rem 0.25rem 0.5rem;
  border-block-end: 1px solid var(--numen-rule);
  background: var(--numen-surface);
}

.chat-page__back {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: 2.75rem;
  block-size: 2.75rem;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--numen-ink);
  cursor: pointer;
}

.chat-page__title {
  flex: 1;
  min-inline-size: 0;
  overflow: hidden;
  margin: 0;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chat-page__model {
  flex: none;
  max-inline-size: 50%;
  block-size: 2.75rem;
  overflow: hidden;
  padding: 0 0.5rem;
  border: 0;
  background: transparent;
  color: var(--numen-accent);
  font: inherit;
  font-size: var(--numen-text-2);
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}

.chat-page__back:focus-visible,
.chat-page__model:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
  border-radius: var(--numen-radius);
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

.chat-page__step {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin: 0;
  color: var(--numen-hushed);
  font-size: 0.9375rem;
}
</style>
