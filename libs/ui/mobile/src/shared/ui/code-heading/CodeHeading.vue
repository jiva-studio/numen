<script setup lang="ts">
/** A code at the head of a page, centred: an icon, the name of the code under it, and the whole code under that. */
import type { Component } from 'vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ icon: Component; title: string; code: string }>()
</script>

<template>
  <section class="numen code-heading" :aria-label="title">
    <component :is="icon" class="code-heading__icon" :size="48" :stroke-width="1.5" aria-hidden="true" />
    <span class="code-heading__title">{{ title }}</span>
    <span class="code-heading__code">{{ code }}</span>
  </section>
</template>

<style scoped>
.code-heading {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  align-items: center;
  margin-block-end: 1.75rem;
  text-align: center;
}

.code-heading__icon {
  color: var(--numen-accent);
}

.code-heading__title {
  color: var(--numen-ink);
  font-size: 1.25rem;
  font-weight: var(--numen-weight-semibold);
}

.code-heading__code {
  color: var(--numen-hushed);
  font-family: var(--numen-font-mono);
  font-size: 1.0625rem;
  letter-spacing: var(--numen-tracking-code);
  white-space: pre;
}
</style>
