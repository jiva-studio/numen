<script setup lang="ts">
/**
 * The answer of the agent while its chat is not on screen: a card above the
 * floating bar. The card grows with the reply up to half the screen height.
 * Dragging the handle raises it to at most three quarters. The text
 * scrolls and stays where the reader left it while more arrives. An
 * unfinished mark at the end of the arriving text is drawn as finished. A
 * swipe down past the minimum height closes the card. Each of the `actions` is a button of
 * its own under the card. The card is a status region, so a screen reader
 * announces it.
 * The optional `before` slot holds what the person already saw and the next message, above the arriving answer.
 */
import { Prose } from '@numen/ui'
import { computed, useTemplateRef } from 'vue'
import { finishMarks } from '@/shared/lib/markdown'
import type { AnswerCardProps } from './AnswerCard.types'
import AnswerCardAction from './AnswerCardAction.vue'
import AnswerCardStep from './AnswerCardStep.vue'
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
  dismiss: []
  act: [id: string]
  follow: [href: string, press: MouseEvent]
}>()

const slots = defineSlots<{ before?: () => unknown }>()

/* --------------------------------- State ---------------------------------- */
const shownText = computed(() => (props.isRunning ? finishMarks(props.text) : props.text))
const isWaiting = computed(() => props.isRunning && !props.text.trim() && !slots.before)
const { limit, isMoving, canResize, onPointerDown } = useAnswerHeight(
  useTemplateRef<HTMLElement>('sheet'),
  () => emit('dismiss'),
)

/* -------------------------------- Handlers -------------------------------- */
function onFollow(href: string, press: MouseEvent): void {
  emit('follow', href, press)
}

function onAct(id: string): void {
  emit('act', id)
}
</script>

<template>
  <div
    class="numen answer-card"
    :class="{ 'answer-card--moving': isMoving }"
    role="status"
  >
    <div class="answer-card__shade" />
    <div
      ref="sheet"
      class="answer-card__sheet card-numen"
      :class="{ 'answer-card__sheet--resized': limit !== undefined }"
      :style="{ blockSize: limit }"
    >
      <div
        v-if="!isWaiting && canResize"
        role="separator"
        class="answer-card__handle"
        :aria-label="title"
        @pointerdown="onPointerDown"
      />
      <div
        class="answer-card__text"
        :class="{ 'answer-card__waiting': isWaiting, 'answer-card__text--running': isRunning }"
      >
        <slot name="before" />
        <Prose
          v-if="text && !isWaiting"
          :text="shownText"
          :is-arriving="isRunning"
          :links="links"
          :unresolved="unresolved"
          @follow="onFollow"
        />
        <AnswerCardStep v-if="isRunning" :text="step" is-running />
        <AnswerCardStep v-else-if="note" :text="note" :is-running="false" />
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

.answer-card--moving .answer-card__sheet {
  transition: none;
}

.answer-card.sink-numen {
  pointer-events: none;
  animation: answer-card-dismiss 200ms ease-in both;
}

@keyframes answer-card-dismiss {
  from {
    clip-path: inset(0);
  }

  65% {
    opacity: 1;
  }

  to {
    clip-path: inset(100% 0 0);
    opacity: 0;
  }
}

.answer-card__shade,
.answer-card__sheet {
  grid-area: 1 / 1;
}

.answer-card__shade {
  border-radius: var(--numen-radius-sheet);
  box-shadow: var(--numen-panel-shadow);
}

.answer-card__sheet {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: 1.5rem minmax(0, 1fr);
  box-sizing: border-box;
  max-block-size: 50dvh;
  overflow: hidden;
  box-shadow: none;
  transition: block-size var(--numen-motion) var(--numen-easing);
}

.answer-card__sheet--resized {
  max-block-size: 75dvh;
}

.answer-card__handle {
  grid-area: 1 / 1;
  position: relative;
  z-index: 1;
  display: grid;
  place-items: center;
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
  animation: answer-card-handle-in var(--numen-motion) var(--numen-easing);
}

@keyframes answer-card-handle-in {
  from {
    opacity: 0;
    transform: scaleX(0.5);
  }
}

/* The text fades under the handle as it scrolls. */
.answer-card__handle::after {
  content: '';
  position: absolute;
  inset-inline: 0;
  inset-block-start: calc(100% - 0.125rem);
  block-size: 0.375rem;
  background: linear-gradient(var(--numen-raised), transparent);
  pointer-events: none;
}

.answer-card__text {
  grid-area: 2 / 1;
  min-block-size: 0;
  margin-block-start: -0.125rem;
  padding: 0 1.125rem;
  overflow-y: auto;
  overflow-wrap: anywhere;
  overscroll-behavior: contain;
  line-height: var(--numen-line-height-loose);
}

.answer-card__text > :deep(.prose-numen) {
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-relaxed);
}

.answer-card__waiting {
  grid-area: 1 / 1 / -1;
  display: flex;
  align-items: center;
  block-size: var(--numen-float-size);
  margin: 0;
}

/* The text fades out at the bottom too; at its end the fade lies below the last line. */
.answer-card__text:not(.answer-card__waiting)::after {
  content: '';
  position: sticky;
  inset-block-end: 0;
  display: block;
  block-size: 1.25rem;
  background: linear-gradient(transparent, var(--numen-raised));
  pointer-events: none;
}

.answer-card__text--running::after {
  margin-block-start: -1.25rem;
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
  .answer-card__handle::before {
    animation: none;
  }

  .answer-card,
  .answer-card__sheet {
    transition: none;
  }

  .answer-card.sink-numen {
    animation: none;
  }

  .answer-card-actions-enter-active,
  .answer-card-actions-leave-active {
    transition: none;
  }
}
</style>
