<script setup lang="ts">
/** What does not work, one row under another; a row whose problem a page solves is a button that opens it. */
import { SheetStatus } from '@numen/mobile-ui'
import type { Problem } from '../lib/problems'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ problems: readonly Problem[] }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [section: NonNullable<Problem['section']>] }>()

/* -------------------------------- Handlers -------------------------------- */
function onOpen(problem: Problem): void {
  if (problem.section) emit('open', problem.section)
}
</script>

<template>
  <div class="problem-rows">
    <SheetStatus
      v-for="problem in problems"
      :key="problem.id"
      :title="problem.title"
      :detail="problem.detail"
      :tone="problem.tone === 'info' ? undefined : problem.tone"
      :is-tappable="problem.section !== undefined"
      data-testid="problem"
      @open="onOpen(problem)"
    />
  </div>
</template>

<style scoped>
.problem-rows {
  display: flex;
  flex-direction: column;
  gap: var(--numen-sheet-inset);
}
</style>
