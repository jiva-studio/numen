<script setup lang="ts">
import { computed } from 'vue'
import { getSyncBadgeDetail, getSyncBadgeLabel } from '../lib/syncBadge'
import type { SyncPhase } from '../model/sync'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  phase: SyncPhase
  reason?: string
}>()

/* --------------------------------- State ---------------------------------- */
const label = computed(() => getSyncBadgeLabel(props.phase))
const detail = computed(() => getSyncBadgeDetail(props.phase, props.reason))
</script>

<template>
  <span v-if="phase !== 'hidden'" class="sync-badge" role="status" :aria-label="detail">
    <span
      class="sync-badge__dot"
      :class="{
        'sync-badge__dot--syncing': phase === 'syncing' || phase === 'updatingKey',
        'sync-badge__dot--waiting':
          phase === 'waiting' ||
          phase === 'notSyncing' ||
          phase === 'conflict' ||
          phase === 'paused',
      }"
      aria-hidden="true"
    />
    <span class="sync-badge__label">{{ label }}</span>
  </span>
</template>
