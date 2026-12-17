<script setup lang="ts">
/**
 * What the agent answered in a chat: plain text, not in a bubble. When the
 * answer did something, a line above the text says what, after a done mark,
 * with the buttons Open and Undo under it; once undone the line is struck
 * through, says so, and the buttons are gone. Anything the answer lists goes
 * in the default slot, under the text.
 */
import { Check } from '@lucide/vue'
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    text?: string
    action?: string
    isUndone?: boolean
    openLabel: string
    undoLabel: string
    undoneLabel: string
  }>(),
  { text: '', action: '', isUndone: false },
)

const emit = defineEmits<{ open: []; undo: [] }>()

const actionText = computed(() =>
  props.isUndone ? `${props.action} — ${props.undoneLabel}` : props.action,
)

function onOpen(): void {
  emit('open')
}

function onUndo(): void {
  emit('undo')
}
</script>

<template>
  <div class="numen reply-text">
    <p v-if="action" class="reply-text__done" :class="{ 'reply-text__done--undone': isUndone }">
      <Check class="reply-text__mark" :size="16" aria-hidden="true" />
      <span>{{ actionText }}</span>
    </p>
    <div v-if="action && !isUndone" class="reply-text__buttons">
      <button type="button" class="reply-text__button" @click="onOpen">{{ openLabel }}</button>
      <button type="button" class="reply-text__button" @click="onUndo">{{ undoLabel }}</button>
    </div>
    <p v-if="text" class="reply-text__text">{{ text }}</p>
    <slot />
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

.reply-text__done--undone {
  text-decoration: line-through;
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
