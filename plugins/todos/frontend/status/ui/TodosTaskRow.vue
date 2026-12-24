<script setup lang="ts">
/**
 * One task row inside the todos popover.
 */
import { getNoteTitle } from '../model/useTaskGroups'
import { taskDoneLabel, WORDS as words } from '../../words'
import type { Task } from '../../types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  task: Task
  isRecurring: boolean
  isTickable: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'tick', task: Task): void
  (event: 'open', target: { path: string; line: number; raw: string }): void
  (event: 'tip-open', payload: { event: Event; text: string }): void
  (event: 'tip-close'): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onTick() {
  emit('tick', props.task)
}

function onOpen() {
  emit('open', { path: props.task.path, line: props.task.line, raw: props.task.raw })
}

function onTipOpen(event: Event) {
  emit('tip-open', { event, text: props.isRecurring ? words.recurringNotTickable : '' })
}

function onTipClose() {
  emit('tip-close')
}
</script>

<template>
  <li class="todos-status__row">
    <span
      class="todos-status__tick"
      @mouseenter="onTipOpen"
      @mouseleave="onTipClose"
      @focusin="onTipOpen"
      @focusout="onTipClose"
    >
      <input
        type="checkbox"
        :aria-disabled="!isTickable"
        :aria-label="taskDoneLabel(task.text)"
        @click.prevent="onTick"
      />
    </span>
    <button type="button" class="todos-status__text" @click="onOpen">
      {{ task.text }}
    </button>
    <span v-if="task.due" class="todos-status__due">{{ task.due }}</span>
    <span class="todos-status__note">{{ getNoteTitle(task.path) }}</span>
  </li>
</template>

<style scoped>
.todos-status__row {
  display: flex;
  align-items: center;
  gap: calc(0.5 * var(--numen-chrome-unit));
  padding: calc(0.25 * var(--numen-chrome-unit)) calc(0.5 * var(--numen-chrome-unit));
  font-size: var(--numen-chrome-text-2);
  border-radius: var(--numen-chrome-radius);
}

.todos-status__row:hover {
  background: var(--numen-selection-away);
}

.todos-status__tick {
  display: inline-flex;
  flex: none;
}

.todos-status__row input[type='checkbox'][aria-disabled='true'] {
  cursor: not-allowed;
  opacity: 0.5;
}

.todos-status__row input[type='checkbox'] {
  flex: none;
  inline-size: 1em;
  block-size: 1em;
  margin: 0;
  accent-color: var(--numen-accent);
}

.todos-status__text {
  flex: 1;
  min-width: 0;
  padding: 0;
  overflow: hidden;
  background: none;
  border: none;
  color: inherit;
  font: inherit;
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}

.todos-status__due,
.todos-status__note {
  flex: none;
  color: var(--numen-hushed);
}
</style>
