<script setup lang="ts">
/** The words at the start of the last row of a message field that empty it. A press leaves the focus where it is. */

/* --------------------------------- Props ---------------------------------- */
defineProps<{ label: string }>()
</script>

<template>
  <button type="button" class="numen clear-button" @pointerdown.prevent>{{ label }}</button>
</template>

<style scoped>
.clear-button {
  position: absolute;
  inset-inline-start: 0.5rem;
  inset-block-end: 0.4375rem;
  display: grid;
  place-items: center;
  block-size: 2.5rem;
  padding: 0 0.75rem;
  border: 0;
  background: transparent;
  color: var(--numen-hushed);
  font: inherit;
  font-size: 0.9375rem;
  font-weight: var(--numen-weight-semibold);
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.clear-button:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
  border-radius: var(--numen-radius);
}
</style>
