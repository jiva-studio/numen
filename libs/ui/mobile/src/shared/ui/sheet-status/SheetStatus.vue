<script setup lang="ts">
/**
 * What does not work, at the head of a sheet: one row on a tinted ground, a short title and a quieter line
 * under it. An alarm stops something until the person acts; a caution does not. With `isTappable` the row is a button
 * with a chevron that opens where the person solves it.
 */
import { ChevronRight } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{
    title: string
    detail?: string
    tone?: 'alarm' | 'caution'
    isTappable?: boolean
  }>(),
  { detail: '', tone: 'alarm', isTappable: false },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [] }>()
</script>

<template>
  <component
    :is="isTappable ? 'button' : 'div'"
    :type="isTappable ? 'button' : undefined"
    :role="isTappable ? undefined : 'status'"
    class="numen sheet-status"
    :class="[`sheet-status--${tone}`, { 'sheet-status--tappable': isTappable }]"
    @click="isTappable && emit('open')"
  >
    <span class="sheet-status__text">
      <span class="sheet-status__title">{{ title }}</span>
      <span v-if="detail" class="sheet-status__detail">{{ detail }}</span>
    </span>
    <ChevronRight v-if="isTappable" class="sheet-status__chevron" :size="18" aria-hidden="true" />
  </component>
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

.sheet-status--tappable {
  inline-size: 100%;
  border: 0;
  font: inherit;
  text-align: start;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.sheet-status--tappable:active {
  background-image: var(--numen-press-layer);
}

.sheet-status--tappable:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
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

.sheet-status__chevron {
  flex: none;
  color: var(--numen-hushed);
}
</style>
