<script setup lang="ts">
/**
 * What the agent answered in a chat: plain text, not in a bubble. When the
 * answer did something, a line above the text says what, after a done mark,
 * with the button Open under it. Anything the answer lists goes in the default
 * slot, under the text. The `note` and a button for each of the `actions` close
 * the answer.
 */
import { Check } from '@lucide/vue'
import type { AnswerAction } from '../answer-card'

withDefaults(
  defineProps<{
    text?: string
    action?: string
    openLabel: string
    note?: string
    actions?: readonly AnswerAction[]
  }>(),
  { text: '', action: '', note: '', actions: () => [] },
)

const emit = defineEmits<{ open: []; act: [id: string] }>()

function onOpen(): void {
  emit('open')
}

function onAct(id: string): void {
  emit('act', id)
}
</script>

<template>
  <div class="numen reply-text">
    <p v-if="action" class="reply-text__done">
      <Check class="reply-text__mark" :size="16" aria-hidden="true" />
      <span>{{ action }}</span>
    </p>
    <div v-if="action" class="reply-text__buttons">
      <button type="button" class="reply-text__button" @click="onOpen">{{ openLabel }}</button>
    </div>
    <p v-if="text" class="reply-text__text">{{ text }}</p>
    <slot />
    <p v-if="note" class="reply-text__note" role="status">{{ note }}</p>
    <div v-if="actions.length > 0" class="reply-text__actions">
      <button
        v-for="one in actions"
        :key="one.id"
        type="button"
        class="reply-text__button"
        @click="onAct(one.id)"
      >
        {{ one.text }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.reply-text {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  color: var(--numen-answer-fg);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-loose);
}

.reply-text__done {
  display: flex;
  gap: 0.5rem;
  align-items: flex-start;
  margin: 0;
  color: var(--numen-hushed);
  font-size: 0.9375rem;
  line-height: var(--numen-phone-line);
}

.reply-text__done + .reply-text__buttons {
  margin-block-start: -0.25rem;
}

.reply-text__mark {
  flex: none;
  margin-block-start: 0.25rem;
  color: var(--numen-positive);
}

.reply-text__buttons {
  display: flex;
  gap: 0.5rem;
  padding-inline-start: 1.5rem;
}

.reply-text__note {
  margin: 0;
  color: var(--numen-hushed);
  font-size: 0.9375rem;
  line-height: var(--numen-phone-line);
  overflow-wrap: anywhere;
}

.reply-text__actions {
  display: flex;
  gap: 0.5rem;
}

.reply-text__button {
  block-size: 2.75rem;
  padding: 0 0.75rem;
  border: 1px solid var(--numen-rule);
  border-radius: var(--numen-radius);
  background: var(--numen-raised);
  color: var(--numen-ink);
  font: inherit;
  font-size: 0.875rem;
  font-weight: var(--numen-weight-medium);
  cursor: pointer;
}

.reply-text__button:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: 0.125rem;
}

.reply-text__text {
  margin: 0;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
</style>
