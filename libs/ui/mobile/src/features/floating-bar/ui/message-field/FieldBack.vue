<script setup lang="ts">
/** Back at the start of a message field: a mark with no frame of its own. */
import { ChevronLeft } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ label: string }>()
</script>

<template>
  <button type="button" class="numen field-back field-back-numen" :aria-label="label">
    <ChevronLeft :size="22" aria-hidden="true" />
  </button>
</template>

<style scoped>
.field-back {
  display: grid;
  place-items: center;
  inline-size: 2.5rem;
  block-size: 2.75rem;
  padding: 0;
  border-radius: var(--numen-radius-pill);
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.field-back:active {
  background: var(--numen-selection-match);
}

.field-back:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}
</style>
