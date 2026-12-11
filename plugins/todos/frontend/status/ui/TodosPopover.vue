<script setup lang="ts">
/**
 * Popover body listing the grouped todo sections.
 */
import { Tooltip, useTooltip } from '@numen/ui'
import type { TaskGroup } from '../model/useTaskGroups'
import type { Task } from '../../types'
import TodosTaskRow from './TodosTaskRow.vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  groups: readonly TaskGroup[]
  isRecurring: (task: Task) => boolean
  isTickable: (task: Task) => boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'tick', task: Task): void
  (event: 'open', target: { path: string; line: number; raw: string }): void
}>()

/* --------------------------------- State ---------------------------------- */
const tip = useTooltip()

/* -------------------------------- Handlers -------------------------------- */
function onTick(task: Task) {
  emit('tick', task)
}

function onOpen(target: { path: string; line: number; raw: string }) {
  emit('open', target)
}

function onTipOpen(payload: { event: Event; text: string }) {
  tip.open(payload.event, payload.text)
}

function onTipClose() {
  tip.close()
}
</script>

<template>
  <div class="todos-status__popover">
    <section v-for="group in groups" :key="group.key" class="todos-status__group">
      <h3 class="todos-status__heading">
        {{ group.label }}
        <span class="todos-status__total">{{ group.total }}</span>
      </h3>
      <ul class="todos-status__list">
        <TodosTaskRow
          v-for="task in group.tasks"
          :key="`${task.path}:${task.line}`"
          :task="task"
          :is-recurring="isRecurring(task)"
          :is-tickable="isTickable(task)"
          @tick="onTick"
          @open="onOpen"
          @tip-open="onTipOpen"
          @tip-close="onTipClose"
        />
      </ul>
    </section>
    <Teleport to="body">
      <Tooltip v-if="tip.at.value && tip.text.value" :id="tip.id" :at="tip.at.value">
        {{ tip.text.value }}
      </Tooltip>
    </Teleport>
  </div>
</template>

<style scoped>
.todos-status__popover {
  --popover-width: 24rem;
  --popover-max-height: 22rem;
  --popover-pad: 0.5rem;
  width: var(--popover-width);
  max-width: calc(100vw - 1rem);
  max-height: var(--popover-max-height);
  padding: var(--popover-pad);
  overflow-y: auto;
}

.todos-status__popover .todos-status__heading {
  margin: 0;
  padding: 0.25rem 0.5rem;
  font-size: var(--numen-text-1);
  font-weight: var(--numen-weight-semibold);
  color: var(--numen-hushed);
}

.todos-status__popover .todos-status__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.todos-status__popover :deep(.todos-status__row) {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.25rem 0.5rem;
  font-size: var(--numen-text-2);
  border-radius: var(--numen-radius);
}

.todos-status__popover :deep(.todos-status__row:hover) {
  background: var(--numen-selection-away);
}

.todos-status__popover :deep(.todos-status__tick) {
  display: inline-flex;
  flex: none;
}

.todos-status__popover :deep(.todos-status__row input[type='checkbox'][aria-disabled='true']) {
  cursor: not-allowed;
  opacity: 0.5;
}

.todos-status__popover :deep(.todos-status__row input[type='checkbox']) {
  flex: none;
  inline-size: 1em;
  block-size: 1em;
  margin: 0;
  accent-color: var(--numen-accent);
}

.todos-status__popover :deep(.todos-status__text) {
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

.todos-status__popover :deep(.todos-status__due),
.todos-status__popover :deep(.todos-status__note) {
  flex: none;
  color: var(--numen-hushed);
}
</style>
