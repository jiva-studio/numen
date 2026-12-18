<script setup lang="ts">
/** The health items of the plugins, one line each: what a plugin says does not work. */
import { TriangleAlert } from '@lucide/vue'
import type { HealthLine } from '../../lib/line'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ lines: readonly HealthLine[] }>()
</script>

<template>
  <ul class="plugin-health">
    <li v-for="line in lines" :key="line.id" class="plugin-health__line" data-testid="health-line">
      <TriangleAlert class="plugin-health__lead" :size="20" aria-hidden="true" />
      {{ line.text }}
    </li>
  </ul>
</template>

<style scoped>
.plugin-health {
  margin: 0;
  padding: 0;
  list-style: none;
}

.plugin-health__line {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  box-sizing: border-box;
  min-block-size: var(--numen-sheet-row);
  padding: 0.5rem 0.75rem;
  color: var(--numen-ink);
}

.plugin-health__lead {
  flex: none;
  inline-size: var(--numen-sheet-lead);
}
</style>
