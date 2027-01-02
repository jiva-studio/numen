<script setup lang="ts">
/** A row of quiet icons, each an action on what is above it. A marked one is in the accent colour. */
import type { IconAction } from './IconActions.types'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ actions: readonly IconAction[] }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [id: string] }>()
</script>

<template>
  <div class="numen icon-actions">
    <button
      v-for="one in actions"
      :key="one.id"
      type="button"
      class="icon-actions__button"
      :class="{ 'icon-actions__button--marked': one.isMarked }"
      :aria-label="one.text"
      :aria-pressed="one.isMarked"
      @click="emit('act', one.id)"
    >
      <component :is="one.icon" :size="18" aria-hidden="true" />
    </button>
  </div>
</template>

<style scoped>
/* The first icon is in line with the text above, and its button reaches past it and into the gap above. */
.icon-actions {
  display: flex;
  margin-block-start: -0.625rem;
  margin-inline-start: -0.8125rem;
}

.icon-actions__button {
  display: grid;
  place-items: center;
  inline-size: 2.75rem;
  block-size: 2.75rem;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--numen-hushed);
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.icon-actions__button--marked,
.icon-actions__button:active {
  color: var(--numen-accent);
}

.icon-actions__button:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}
</style>
