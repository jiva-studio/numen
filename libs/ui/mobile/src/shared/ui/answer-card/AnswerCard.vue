<script setup lang="ts">
/**
 * The answer of the agent while its chat is not on screen: a card above the
 * floating bar. While the agent works, a spinner and the step it runs now head
 * the card, and the text grows under them as it arrives, up to six lines that
 * keep its end in view. Tapping the card opens the answer, and Close or a swipe down
 * puts the card away. An `actionLabel` adds a button of that label under the
 * text that acts on the answer without opening it. The card is a status region,
 * so a screen reader announces it.
 */
import { X } from '@lucide/vue'
import { Spinner } from '@numen/ui'
import { ref } from 'vue'
import { isDismissSwipe } from '@/shared/lib/gesture'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    text: string
    step?: string
    isRunning?: boolean
    openLabel: string
    closeLabel: string
    actionLabel?: string
  }>(),
  { step: '', isRunning: false },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: []; dismiss: []; act: [] }>()

/* --------------------------------- State ---------------------------------- */
const startY = ref<number | null>(null)
const isSwiped = ref(false)

/* -------------------------------- Handlers -------------------------------- */
function onPointerDown(event: PointerEvent): void {
  startY.value = event.clientY
  isSwiped.value = false
}

function onPointerUp(event: PointerEvent): void {
  const from = startY.value
  startY.value = null
  if (from === null || !isDismissSwipe(event.clientY - from)) return
  isSwiped.value = true
  emit('dismiss')
}

function onOpen(): void {
  if (isSwiped.value) return
  emit('open')
}

function onClose(): void {
  emit('dismiss')
}

function onAct(): void {
  emit('act')
}

/* -------------------------------- Helpers --------------------------------- */
function getOpenLabel(): string {
  const shown = [props.isRunning ? props.step : '', props.text].filter(Boolean).join(' — ')
  return [props.openLabel, shown].filter(Boolean).join(': ')
}
</script>

<template>
  <div
    class="numen answer-card card-numen rise-numen"
    role="status"
    @pointerdown="onPointerDown"
    @pointerup="onPointerUp"
  >
    <button type="button" class="answer-card__open" :aria-label="getOpenLabel()" @click="onOpen">
      <span v-if="isRunning" class="answer-card__step">
        <Spinner />
        <span class="answer-card__step-text">{{ step }}</span>
      </span>
      <span v-if="text" class="answer-card__reply">
        <span>{{ text }}</span>
      </span>
    </button>
    <button v-if="actionLabel" type="button" class="answer-card__action" @click="onAct">
      {{ actionLabel }}
    </button>
    <button type="button" class="answer-card__close" :aria-label="closeLabel" @click="onClose">
      <X :size="20" aria-hidden="true" />
    </button>
  </div>
</template>

<style scoped>
/* The text takes the width beside Close; an action sits in a row of its own under the text. */
.answer-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  box-sizing: border-box;
  min-inline-size: 0;
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  touch-action: none;
  transform-origin: 85% 100%;
}

.answer-card__open {
  display: flex;
  grid-row: 1;
  grid-column: 1;
  flex-direction: column;
  gap: 0.375rem;
  justify-content: center;
  min-inline-size: 0;
  min-block-size: 3rem;
  padding: 0.8125rem 0 0.8125rem 1.125rem;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  line-height: var(--numen-line-height-snug);
  text-align: start;
  cursor: pointer;
}

.answer-card__step {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  min-inline-size: 0;
  color: var(--numen-hushed);
}

.answer-card__step-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Six lines of the snug line height, laid out from the end: the overflow is cut at the start, so the latest words stay in view. */
.answer-card__reply {
  display: flex;
  flex-direction: column-reverse;
  max-block-size: 7.5em;
  overflow: hidden;
  overflow-wrap: anywhere;
}

.answer-card__action {
  grid-row: 2;
  grid-column: 1;
  justify-self: start;
  min-block-size: 2.75rem;
  margin-block-start: -0.5rem;
  padding: 0 1.125rem;
  border: 0;
  background: transparent;
  color: var(--numen-accent);
  font: inherit;
  cursor: pointer;
}

.answer-card__close {
  display: grid;
  grid-row: 1;
  grid-column: 2;
  place-items: center;
  inline-size: 2.75rem;
  block-size: 2.75rem;
  margin: 0.125rem 0.25rem 0 0;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--numen-hushed);
  cursor: pointer;
}

.answer-card__open:focus-visible,
.answer-card__action:focus-visible,
.answer-card__close:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
  border-radius: var(--numen-radius-sheet);
}
</style>
