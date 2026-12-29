<script setup lang="ts">
/** A button under the card of an answer, its text on one line. */
import type { AnswerAction } from './AnswerCard.types'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ action: AnswerAction }>()
</script>

<template>
  <button
    type="button"
    class="sheet-button-numen card-numen answer-card-action"
    :class="{ 'answer-card-action--main': action.isMain }"
  >
    <span class="answer-card-action__text">{{ action.text }}</span>
  </button>
</template>

<style scoped>
.answer-card-action {
  background: var(--numen-raised);
  box-shadow: var(--numen-phone-button-shadow);
}

.answer-card-action__text {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.answer-card-action--main {
  border-color: var(--numen-phone-accent-edge);
  background: var(--numen-accent);
  color: var(--numen-accent-ink);
}

.answer-card-action:active {
  background-image: var(--numen-press-layer);
}
</style>
