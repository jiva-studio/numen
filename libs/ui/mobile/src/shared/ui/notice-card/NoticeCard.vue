<script setup lang="ts">
/**
 * What a settings page says in place of rows, or about the group above it: a title, and a text where there is more to say, on
 * a card like that of a group, announced by a screen reader when it comes. It tells of a state and not of an alarm.
 */
import { Info } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title: string; text?: string }>(), { text: '' })
</script>

<template>
  <div class="numen notice-card" role="status">
    <Info class="notice-card__icon" :size="20" aria-hidden="true" />
    <div class="notice-card__body">
      <p class="notice-card__title">{{ title }}</p>
      <p v-if="text" class="notice-card__text">{{ text }}</p>
    </div>
  </div>
</template>

<style scoped>
.notice-card {
  display: flex;
  gap: var(--numen-sheet-row-pad);
  align-items: flex-start;
  box-sizing: border-box;
  margin-block-end: 1.5rem;
  padding: 1rem calc(var(--numen-sheet-inset) + var(--numen-sheet-row-pad));
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-raised);
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
}

.notice-card__icon {
  flex: none;
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
}

.notice-card__body {
  flex: 1;
  min-inline-size: 0;
}

.notice-card__title,
.notice-card__text {
  margin: 0;
  overflow-wrap: anywhere;
  text-wrap: pretty;
}

.notice-card__title {
  line-height: var(--numen-phone-line);
}

.notice-card__text {
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height-relaxed);
}
</style>
