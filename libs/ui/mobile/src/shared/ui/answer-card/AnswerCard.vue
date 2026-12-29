<script setup lang="ts">
/**
 * The answer of the agent while its chat is not on screen: a card above the
 * floating bar. Its head has the title, or a spinner and the step while the
 * agent works, and the button that opens the chat. The text is Markdown whose
 * links are followed. The card grows with it up to half of the screen, then
 * the text scrolls; it stays where the reader left it while more arrives. An
 * unfinished mark at the end of the arriving text is drawn as finished. A
 * swipe down on the head closes the card. Each of the `actions` is a button of
 * its own under the card. The card is a status region, so a screen reader
 * announces it.
 */
import { Prose } from '@numen/ui'
import { computed } from 'vue'
import { finishMarks } from '@/shared/lib/markdown'
import type { AnswerCardProps } from './AnswerCard.types'
import AnswerCardHead from './AnswerCardHead.vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<AnswerCardProps>(), {
  links: () => [],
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

/* --------------------------------- State ---------------------------------- */
const heading = computed(() => (props.isRunning ? props.step : props.title))
const shownText = computed(() => (props.isRunning ? finishMarks(props.text) : props.text))

/* -------------------------------- Handlers -------------------------------- */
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
    <div class="answer-card__sheet card-numen">
      <AnswerCardHead
        :heading="heading"
        :is-running="isRunning"
        :is-waiting="isRunning && !text"
        :open-label="openLabel"
        @open="emit('open')"
        @dismiss="emit('dismiss')"
      />
      <div v-if="text" class="answer-card__text">
        <Prose :text="shownText" :is-arriving="isRunning" :links="links" @follow="onFollow" />
      </div>
    </div>
    <Transition name="answer-card-actions">
      <div v-if="actions.length > 0" class="answer-card__actions">
        <button
          v-for="action in actions"
          :key="action.id"
          type="button"
          class="sheet-button-numen card-numen answer-card__action"
          :class="{ 'answer-card__action--main': action.isMain }"
          @click="onAct(action.id)"
        >
          <span class="answer-card__action-text">{{ action.text }}</span>
        </button>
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
  max-block-size: 50dvh;
  overflow: hidden;
  box-shadow: none;
}

.answer-card__text {
  min-block-size: 0;
  padding: 0.625rem 1.125rem 0;
  overflow-y: auto;
  overflow-wrap: anywhere;
  overscroll-behavior: contain;
  line-height: var(--numen-line-height-loose);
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

.answer-card__action {
  background: var(--numen-raised);
  box-shadow: var(--numen-phone-button-shadow);
}

.answer-card__action-text {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.answer-card__action--main {
  border-color: var(--numen-phone-accent-edge);
  background: var(--numen-accent);
  color: var(--numen-accent-ink);
}

.answer-card__action:active {
  background-image: var(--numen-press-layer);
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
