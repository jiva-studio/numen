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
