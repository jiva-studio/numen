<script setup lang="ts">
/**
 * The answer of the agent while its chat is not on screen: a card above the
 * floating bar. Its head has the title, or a spinner and the step while the
 * agent works, and the button that opens the chat. The text is Markdown whose
 * links are followed. The card opens at half the screen height.
 * Dragging the handle raises it to at most three quarters. The text
 * scrolls and stays where the reader left it while more arrives. An
 * unfinished mark at the end of the arriving text is drawn as finished. A
 * swipe down on the head closes the card. Each of the `actions` is a button of
 * its own under the card. The card is a status region, so a screen reader
 * announces it.
 * The optional `before` slot holds what the person already saw and the next message, above the arriving answer.
 */
import { Check, Copy, MessageCircle } from '@lucide/vue'
import { Prose, Spinner } from '@numen/ui'
import { computed, ref, useTemplateRef, watch } from 'vue'
import { finishMarks } from '@/shared/lib/markdown'
import type { AnswerCardProps } from './AnswerCard.types'
import AnswerCardAction from './AnswerCardAction.vue'
import { useAnswerHeight } from './useAnswerHeight'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<AnswerCardProps>(), {
  links: () => [],
  unresolved: () => [],
  actions: () => [],
  step: '',
  isRunning: false,
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  open: []
  dismiss: []
  act: [id: string]
  follow: [href: string, press: MouseEvent]
}>()

defineSlots<{ before?: () => unknown }>()

/* --------------------------------- State ---------------------------------- */
const shownText = computed(() => (props.isRunning ? finishMarks(props.text) : props.text))
const isCopied = ref(false)
const { limit, onPointerDown } = useAnswerHeight(
  useTemplateRef<HTMLElement>('sheet'),
  () => emit('dismiss'),
)

/* --------------------------------- Hooks ---------------------------------- */
watch(() => props.text, () => { isCopied.value = false })

/* -------------------------------- Handlers -------------------------------- */
async function onCopy(): Promise<void> {
  if (!props.text) return
  await navigator.clipboard.writeText(props.text)
  isCopied.value = true
}

function onFollow(href: string, press: MouseEvent): void {
  emit('follow', href, press)
}

function onAct(id: string): void {
  emit('act', id)
}
</script>

<template>
  <div class="numen answer-card rise-numen" role="status">
    <div class="answer-card__shade" />
    <div ref="sheet" class="answer-card__sheet card-numen" :style="{ '--answer-limit': limit }">
      <div
        role="separator"
        class="answer-card__handle"
        :aria-label="title"
        @pointerdown="onPointerDown"
      />
      <button
        type="button"
        class="answer-card__tool answer-card__copy"
        :disabled="!text"
        :aria-label="isCopied ? 'Copied' : 'Copy answer'"
        @click="onCopy"
      >
        <Check v-if="isCopied" :size="18" aria-hidden="true" />
        <Copy v-else :size="18" aria-hidden="true" />
      </button>
      <button
        type="button"
        class="answer-card__tool answer-card__open"
        :aria-label="openLabel"
        @click="emit('open')"
      >
        <MessageCircle :size="18" aria-hidden="true" />
        <span>{{ openLabel }}</span>
      </button>
      <div class="answer-card__text">
        <slot name="before" />
        <Prose
          v-if="text"
          :text="shownText"
          :is-arriving="isRunning"
          :links="links"
          :unresolved="unresolved"
          @follow="onFollow"
        />
        <p v-if="isRunning" class="answer-card__step">
          <Spinner />
          <span>{{ step }}</span>
        </p>
      </div>
    </div>
    <Transition name="answer-card-actions">
      <div v-if="actions.length > 0" class="answer-card__actions">
        <AnswerCardAction
          v-for="action in actions"
          :key="action.id"
          :action="action"
          @click="onAct(action.id)"
        />
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.answer-card {
  display: grid;
  grid-template-rows: minmax(0, auto);
  grid-template-columns: minmax(0, 1fr);
  isolation: isolate;
  min-inline-size: 0;
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  transform-origin: 85% 100%;
}

.answer-card__shade,
.answer-card__sheet {
  --answer-limit: 50dvh;
  grid-area: 1 / 1;
}

.answer-card__shade {
  border-radius: var(--numen-radius-sheet);
  box-shadow: var(--numen-panel-shadow);
}

.answer-card__sheet {
  position: relative;
  z-index: 1;
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  block-size: clamp(50dvh, var(--answer-limit), 75dvh);
  max-block-size: 100%;
  overflow: hidden;
  box-shadow: none;
}

.answer-card__handle {
  position: relative;
  z-index: 1;
  display: grid;
  flex: none;
  place-items: center;
  block-size: 1.5rem;
  padding: 0;
  border: 0;
  background: transparent;
  cursor: ns-resize;
  touch-action: none;
}

.answer-card__handle::before {
  content: '';
  inline-size: 2.5rem;
  block-size: 0.25rem;
  border-radius: var(--numen-radius-pill);
  background: var(--numen-hushed);
}

.answer-card__tool {
  position: absolute;
  z-index: 2;
  inset-block-start: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  min-inline-size: 2.75rem;
  block-size: 2.75rem;
  box-sizing: border-box;
  gap: 0.375rem;
  padding: 0 0 1.25rem;
  border: 0;
  background: transparent;
  color: var(--numen-hushed);
  font: inherit;
  font-size: 0.875rem;
  cursor: pointer;
}

.answer-card__tool:active {
  color: var(--numen-ink);
}

.answer-card__open {
  inset-inline-end: 1.125rem;
}

.answer-card__copy {
  display: none;
  inset-inline-start: 0.5rem;
}

:global([data-answer-tools="pair"] .answer-card__copy) {
  display: flex;
}

:global([data-answer-tools="pair"] .answer-card__open) {
  inset-inline-end: 0.5rem;
}

:global([data-answer-tools="pair"] .answer-card__open span) {
  display: none;
}

/* The text fades out under the handle as it scrolls. */
.answer-card__handle::after {
  content: '';
  position: absolute;
  inset-inline: 0;
  inset-block-start: 100%;
  block-size: 1.25rem;
  background: linear-gradient(var(--numen-raised), transparent);
  pointer-events: none;
}

.answer-card__text {
  min-block-size: 0;
  padding: 1.25rem 1.125rem 0;
  overflow-y: auto;
  overflow-wrap: anywhere;
  overscroll-behavior: contain;
  line-height: var(--numen-line-height-loose);
}

.answer-card__text > :deep(.prose-numen) {
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-relaxed);
}

.answer-card__step {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin: 0.75rem 0 0;
  color: var(--numen-hushed);
  font-size: 0.9375rem;
}

/* The text fades out at the bottom too; at its end the fade lies below the last line. */
.answer-card__text::after {
  content: '';
  position: sticky;
  inset-block-end: 0;
  display: block;
  block-size: 1.25rem;
  background: linear-gradient(transparent, var(--numen-raised));
  pointer-events: none;
}

/* The buttons lie over the shadow of the card and under the card itself, so they slide out from behind it. */
.answer-card__actions {
  position: relative;
  z-index: 0;
  display: flex;
  gap: 0.5rem;
  margin-block-start: 0.5rem;
}

.answer-card-actions-enter-active,
.answer-card-actions-leave-active {
  transition-duration: var(--numen-motion-page);
  transition-property: margin, transform;
  transition-timing-function: var(--numen-easing-screen);
}

/* The card goes down over the buttons while they go up behind it. */
.answer-card-actions-enter-from,
.answer-card-actions-leave-to {
  margin-block-start: -3rem;
  transform: translateY(-1.5rem);
}

@media (prefers-reduced-motion: reduce) {
  .answer-card-actions-enter-active,
  .answer-card-actions-leave-active {
    transition: none;
  }
}
</style>
