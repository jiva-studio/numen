<script setup lang="ts">
/**
 * The head of the card of an answer: a spinner while the agent works, the heading, and the button that opens the chat,
 * which comes with the first words of the answer.
 * A swipe down on it closes the card.
 */
import { Spinner } from '@numen/ui'
import { ref } from 'vue'
import { isDismissSwipe } from '@/shared/lib/gesture'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  heading: string
  isRunning: boolean
  isWaiting: boolean
  openLabel: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: []
  dismiss: []
}>()

/* --------------------------------- State ---------------------------------- */
const startY = ref<number | null>(null)

/* -------------------------------- Handlers -------------------------------- */
function onPointerDown(event: PointerEvent): void {
  startY.value = event.clientY
}

function onPointerUp(event: PointerEvent): void {
  const from = startY.value
  startY.value = null
  if (from !== null && isDismissSwipe(event.clientY - from)) emit('dismiss')
}

function onOpen(): void {
  emit('open')
}
</script>

<template>
  <div
    class="answer-card__head"
    :class="{ 'answer-card__head--waiting': isWaiting }"
    @pointerdown="onPointerDown"
    @pointerup="onPointerUp"
  >
    <Spinner v-if="isRunning" class="answer-card__spinner" />
    <span class="answer-card__heading" :class="{ 'answer-card__heading--step': isRunning }">
      {{ heading }}
    </span>
    <button v-if="!isWaiting" type="button" class="answer-card__open" @click="onOpen">
      <span class="answer-card__badge">{{ openLabel }}</span>
    </button>
  </div>
</template>

<style scoped>
.answer-card__head {
  position: relative;
  z-index: 1;
  display: flex;
  flex: none;
  align-items: center;
  gap: 0.5rem;
  box-sizing: border-box;
  min-inline-size: 0;
  min-block-size: 3.125rem;
  padding: 0.375rem 0.75rem 0 1.125rem;
  color: var(--numen-hushed);
  touch-action: none;
}

/* Alone in the card, the head is as high as the floating bar. */
.answer-card__head--waiting {
  min-block-size: var(--numen-float-size);
  padding-block-end: 0.375rem;
}

.answer-card__spinner {
  --spinner-size: 1.125rem;
  --spinner-thickness: 0.125rem;
}

/* The text fades out under the head as it scrolls. */
.answer-card__head::after {
  content: '';
  position: absolute;
  inset-inline: 0;
  inset-block-start: 100%;
  block-size: 1.25rem;
  background: linear-gradient(var(--numen-raised), transparent);
  pointer-events: none;
}

.answer-card__heading {
  flex: 1;
  min-inline-size: 0;
  overflow-wrap: anywhere;
}

.answer-card__heading--step {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* The press area is a thumb high; the badge inside it is not. */
.answer-card__open {
  display: flex;
  flex: none;
  align-items: center;
  min-block-size: 2.75rem;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.answer-card__badge {
  padding: 0.25rem 0.75rem;
  border-radius: var(--numen-radius-pill);
  background: var(--numen-bubble-bg);
  font-size: 0.875em;
  font-weight: var(--numen-weight-semibold);
}

.answer-card__open:active .answer-card__badge {
  background-image: var(--numen-press-layer);
}

.answer-card__open:focus-visible {
  outline: none;
}

.answer-card__open:focus-visible .answer-card__badge {
  outline: var(--numen-ring-width) solid var(--numen-ring);
}
</style>
