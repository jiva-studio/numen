<script setup lang="ts">
/**
 * The chip of the title bar and the popover with the lists Overdue, Today, Next 7 days and No date.
 */
import { computed, ref, watch } from 'vue'
import { ListChecks } from '@lucide/vue'
import { Popover } from '@numen/ui'
import { getChip, type ShownGroups } from '../model/chip'
import { useTaskGroups } from '../model/useTaskGroups'
import { useTaskTicks } from '../model/useTaskTicks'
import { WORDS as words } from '../../words'
import type { Summary, Task, TaskReader, TaskWriter } from '../../types'
import TodosPopover from './TodosPopover.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  summary: Summary | null
  api: TaskReader & TaskWriter
  getToday: () => string
  shown: ShownGroups
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'open', target: { path: string; line: number; raw: string }): void
  (event: 'showError', message: string): void
}>()

/* --------------------------------- State ---------------------------------- */
const isOpen = ref(false)
const chip = computed(() => getChip(props.summary, props.shown))
const label = computed(() => `${words.chipLabel}: ${chip.value.count}`)
const { groups, load } = useTaskGroups(props.api, props.getToday, () => props.shown)
const ticks = useTaskTicks(props.api, props.getToday, load, (message) => emit('showError', message))
const { isRecurring, isTickable } = ticks

/* --------------------------------- Hooks ---------------------------------- */
watch(
  () => [props.summary, props.shown],
  () => {
    if (isOpen.value) load().catch(() => undefined) // the popover keeps the lists it has until the next summary
  },
)

/* -------------------------------- Handlers -------------------------------- */
function onShow() {
  isOpen.value = true
  load().catch(() => undefined) // the popover keeps the lists it has; opening it again reads again
}

function onHide() {
  isOpen.value = false
}

function onTick(task: Task) {
  if (!isTickable(task)) return
  ticks.tick(task).catch(() => emit('showError', words.tickFailed))
}

function onOpen(target: { path: string; line: number; raw: string }) {
  emit('open', target)
}
</script>

<template>
  <Popover
    v-if="chip.isVisible"
    class="todos-status"
    trigger-class="todos-status__trigger"
    :title="words.chipLabel"
    :label="label"
    @open="onShow"
    @close="onHide"
  >
    <template #trigger>
      <ListChecks :size="12" aria-hidden="true" />
      <span>{{ chip.count }}</span>
    </template>
    <template #default>
      <TodosPopover
        :groups="groups"
        :is-recurring="isRecurring"
        :is-tickable="isTickable"
        @tick="onTick"
        @open="onOpen"
      />
    </template>
  </Popover>
</template>
