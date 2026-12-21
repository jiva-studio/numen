<script setup lang="ts">
/** What the plugins say does not work, told in one row: the worst item as the title, the others under it. */
import { computed } from 'vue'
import { SheetStatus } from '@numen/mobile-ui'
import { getHealthSummary, type HealthLine } from '../../lib/line'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ lines: readonly HealthLine[] }>()

/* --------------------------------- State ---------------------------------- */
const summary = computed(() => getHealthSummary(props.lines))
</script>

<template>
  <SheetStatus
    v-if="summary"
    :title="summary.title"
    :detail="summary.detail"
    :tone="summary.severity === 'error' ? 'alarm' : 'caution'"
    data-testid="plugin-health"
  />
</template>
