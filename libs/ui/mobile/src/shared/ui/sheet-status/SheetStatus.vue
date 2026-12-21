<script setup lang="ts">
/**
 * What does not work, at the head of a sheet: one row on a tinted ground, a short title and a quieter line
 * under it. An alarm stops something until the person acts; a caution passes by itself.
 */

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title: string; detail?: string; tone?: 'alarm' | 'caution' }>(), {
  detail: '',
  tone: 'alarm',
})
</script>

<template>
  <div class="numen sheet-status" :class="`sheet-status--${tone}`" role="status">
    <span class="sheet-status__text">
      <span class="sheet-status__title">{{ title }}</span>
      <span v-if="detail" class="sheet-status__detail">{{ detail }}</span>
    </span>
  </div>
</template>

<style scoped>
.sheet-status {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  box-sizing: border-box;
  min-block-size: var(--numen-sheet-row);
  padding: 0.625rem 0.75rem;
  border-radius: var(--numen-radius-sheet-row);
  color: var(--numen-ink);
}

.sheet-status--alarm {
  background: var(--numen-alarm-bg);
}

.sheet-status--caution {
  background: var(--numen-caution-bg);
}

.sheet-status__text {
  flex: 1;
  min-inline-size: 0;
}

.sheet-status__title {
  display: block;
  font-weight: var(--numen-weight-semibold);
}

.sheet-status__detail {
  display: block;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
