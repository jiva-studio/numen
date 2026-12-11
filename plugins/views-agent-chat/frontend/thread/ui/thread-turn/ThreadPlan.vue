<script setup lang="ts">
/**
 * Plan entries rendered inside a plan turn.
 */
import type { Turn } from '../../../types'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  plan: NonNullable<Turn['plan']>
}>()
</script>

<template>
  <ol class="thread__plan text-hushed flex flex-col gap-1">
    <li
      v-for="(item, index) in plan"
      :key="index"
      class="thread__plan-item flex items-baseline gap-2"
      :data-status="item.status"
    >
      <span class="thread__plan-mark" aria-hidden="true" />
      <span class="min-w-0">{{ item.text }}</span>
    </li>
  </ol>
</template>

<style scoped>
.thread__plan {
  margin: 0;
  padding: 0;
  list-style: none;
}

.thread__plan-mark {
  --mark-size: 0.45em;
  flex: none;
  inline-size: var(--mark-size);
  block-size: var(--mark-size);
  border: 1px solid currentColor;
  border-radius: var(--numen-radius-pill);
}

.thread__plan-item[data-status='active'] {
  color: var(--numen-ink);
}

.thread__plan-item[data-status='done'] .thread__plan-mark {
  background: currentColor;
}

.thread__plan-item[data-status='done'] {
  text-decoration: line-through;
}
</style>
