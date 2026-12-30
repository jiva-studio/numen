<script setup lang="ts">
/** The title of a run with the chevron after it, and the line under it. */
import { ChevronDown } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string; meta: string }>()
</script>

<template>
  <span class="history-phone-row__text">
    <span class="history-phone-run__head">
      <span class="history-phone-row__title">{{ title }}</span>
      <ChevronDown class="history-phone-run__mark" :size="16" aria-hidden="true" />
    </span>
    <span class="history-phone-row__meta">{{ meta }}</span>
  </span>
</template>

<style scoped src="./phoneRow.css"></style>

<style scoped>
.history-phone-run__head {
  display: flex;
  line-height: var(--numen-phone-line);
  gap: 0.375rem;
  align-items: center;
}

.history-phone-run__mark {
  flex: none;
  color: var(--numen-hushed);
  transition: rotate var(--numen-motion-page) var(--numen-easing-screen);
}

.history-phone-run--open .history-phone-run__mark {
  rotate: 180deg;
}

@media (prefers-reduced-motion: reduce) {
  .history-phone-run__mark {
    transition: none;
  }
}
</style>
