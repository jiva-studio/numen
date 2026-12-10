<script setup lang="ts">
/** What a card shows in place of its rows: an icon, one title, an optional sentence and an optional action below. */
import type { Component } from 'vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ icon: Component; title: string; text?: string }>()
</script>

<template>
  <div class="empty-block">
    <component :is="icon" class="empty-block__icon" aria-hidden="true" />
    <h3 class="empty-block__title">{{ title }}</h3>
    <p v-if="text !== undefined && text !== ''" class="empty-block__text">{{ text }}</p>
    <div v-if="$slots.default" class="empty-block__action"><slot /></div>
  </div>
</template>

<style scoped>
.empty-block {
  --near: calc(0.75 * var(--numen-inset));
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--near);
  padding-block: calc(3 * var(--numen-inset));
  text-align: center;
}

.empty-block__icon {
  flex: none;
  inline-size: calc(5 * var(--numen-inset));
  block-size: calc(5 * var(--numen-inset));
  margin-block-end: var(--near);
  stroke-width: 1.5;
  color: var(--numen-hushed);
}

.empty-block__title {
  margin: 0;
  font-size: var(--numen-font-size);
  line-height: var(--numen-line-height);
  font-weight: var(--numen-weight-medium);
}

.empty-block__text {
  margin: 0;
  max-inline-size: calc(48 * var(--numen-inset));
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height);
  overflow-wrap: anywhere;
}

.empty-block__action {
  margin-block-start: var(--near);
}
</style>
