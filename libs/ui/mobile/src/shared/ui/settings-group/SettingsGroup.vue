<script setup lang="ts">
/** A group of settings rows on one card, under a small heading when it has one. */

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title?: string }>(), { title: '' })
</script>

<template>
  <section class="numen settings-group">
    <h2 v-if="title" class="settings-group__title">{{ title }}</h2>
    <div class="settings-group__rows">
      <slot />
    </div>
  </section>
</template>

<style scoped>
.settings-group {
  margin-block-end: 1.5rem;
}

.settings-group__title {
  margin: 0 var(--numen-sheet-row-pad) 0.5rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-semibold);
}

.settings-group__rows {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  padding: var(--numen-sheet-inset);
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-raised);
}
</style>
