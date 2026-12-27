<script setup lang="ts">
import { computed } from 'vue'
import { getSyncBadgeDetail, getSyncBadgeLabel } from '../lib/syncBadge'
import type { SyncPhase } from '../api/vaults'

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
  <span class="sync-badge" :aria-label="label">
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
    <span class="sync-badge__label">{{ detail }}</span>
  </span>
</template>
