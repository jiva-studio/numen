<script setup lang="ts">
/**
 * An answer that arrived while its chat is not on screen: a card above the
 * floating bar with the first two lines of it. Tapping the text opens it, the
 * optional action beside it (Undo) acts on it, and a swipe down puts the card
 * away. The card is a status region, so a screen reader announces the text.
 */
import { ref } from 'vue'
import { isDismissSwipe } from '@/shared/lib/gesture'

withDefaults(
  defineProps<{
    text: string
    actionLabel?: string
    openLabel: string
  }>(),
  { actionLabel: '' },
)

const emit = defineEmits<{ open: []; act: []; dismiss: [] }>()

const startY = ref<number | null>(null)
const isSwiped = ref(false)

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

function onAct(): void {
  emit('act')
}
</script>

<template>
  <div
    class="numen answer-card card-numen rise-numen"
    role="status"
    @pointerdown="onPointerDown"
    @pointerup="onPointerUp"
  >
    <button
      type="button"
      class="answer-card__text"
      :aria-label="`${openLabel}: ${text}`"
      @click="onOpen"
    >
      {{ text }}
    </button>
    <button v-if="actionLabel" type="button" class="answer-card__action" @click="onAct">
      {{ actionLabel }}
    </button>
  </div>
</template>

<style scoped>
.answer-card {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  touch-action: none;
  transform-origin: 85% 100%;
}

.answer-card__text {
  display: -webkit-box;
  flex: 1;
  min-inline-size: 0;
  overflow: hidden;
  padding: 0.8125rem 1.125rem;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  line-height: var(--numen-line-height-snug);
  text-align: start;
  cursor: pointer;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
}

.answer-card__action {
  flex: none;
  block-size: 2.75rem;
  padding: 0 1.125rem 0 0.5rem;
  border: 0;
  background: transparent;
  color: var(--numen-accent);
  font: inherit;
  font-weight: var(--numen-weight-semibold);
  cursor: pointer;
}

.answer-card__text:focus-visible,
.answer-card__action:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
  border-radius: var(--numen-radius-sheet);
}
</style>
