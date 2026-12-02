<script setup lang="ts">
import { computed } from 'vue'
import type { SyncPhase } from '../model/sync'
import { WORDS as words } from '../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  phase: SyncPhase
  percent?: number | null
}>()

/* --------------------------------- State ---------------------------------- */
const labels: Partial<Record<SyncPhase, string>> = {
  waiting: words.statusWaiting,
  conflict: words.statusProblem,
  paused: words.statusPaused,
}
const label = computed(() => {
  if (props.phase === 'syncing') {
    return props.percent === undefined || props.percent === null
      ? words.syncingLabel
      : words.syncingPercent(props.percent)
  }
  return labels[props.phase] ?? words.syncedLabel
})
const detail = computed(() => {
  if (props.phase === 'syncing') return words.syncingDetail
  return labels[props.phase] ?? words.syncedDetail
})
</script>

<template>
  <span v-if="phase !== 'hidden'" class="sync-badge" role="status" :aria-label="detail">
    <span
      class="sync-badge__dot"
      :class="{
        'sync-badge__dot--syncing': phase === 'syncing',
        'sync-badge__dot--waiting':
          phase === 'waiting' || phase === 'conflict' || phase === 'paused',
      }"
      aria-hidden="true"
    />
    <span class="sync-badge__label">{{ label }}</span>
  </span>
</template>
