<script setup lang="ts">
/**
 * One thing that does not work, as a tinted card: the whole card is one button that opens it (unless it is static, on the page it would open), and a close control at
 * its end dismisses it. Every card is as tall as the others, one line for each of its two lines.
 */
import { X } from '@lucide/vue'
import type { StackedStatus } from './StatusStack.types'

/* --------------------------------- Props ---------------------------------- */
withDefaults(
  defineProps<{ item: StackedStatus; detail: string; closeLabel: string; isStatic?: boolean }>(),
  { isStatic: false },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: []; dismiss: [] }>()
</script>

<template>
  <div class="numen status-card" :class="`status-card--${item.tone}`">
    <component
      :is="isStatic ? 'div' : 'button'"
      :type="isStatic ? undefined : 'button'"
      class="status-card__open"
      :class="{ 'status-card__open--static': isStatic }"
      @click="isStatic || emit('open')"
    >
      <span class="status-card__title">{{ item.title }}</span>
      <span class="status-card__detail">{{ detail }}</span>
    </component>
    <button
      type="button"
      class="status-card__close"
      :aria-label="`${closeLabel}: ${item.title}`"
      @click="emit('dismiss')"
    >
      <X :size="16" aria-hidden="true" />
    </button>
  </div>
</template>

<style scoped>
.status-card {
  position: relative;
  box-sizing: border-box;
  block-size: var(--numen-phone-status-card);
  border-radius: var(--numen-radius-sheet);
}

.status-card--alarm {
  background: var(--numen-phone-alarm-tint);
}

.status-card--caution {
  background: var(--numen-caution-bg);
}

/* The whole card is the button, so a press lights all of it. */
.status-card__open {
  display: flex;
  flex-direction: column;
  justify-content: center;
  box-sizing: border-box;
  inline-size: 100%;
  block-size: 100%;
  min-inline-size: 0;
  padding: 0.75rem 3.5rem 0.75rem 1rem;
  border: 0;
  border-radius: inherit;
  background: transparent;
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-phone-text);
  text-align: start;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}

.status-card__open:active {
  background: var(--numen-selection-match);
}

.status-card__open--static,
.status-card__open--static:active {
  background: transparent;
  cursor: default;
}

.status-card__title,
.status-card__detail {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.status-card__title {
  font-weight: var(--numen-weight-semibold);
}

.status-card__detail {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.status-card__close {
  position: absolute;
  inset-block-start: 50%;
  inset-inline-end: 0.25rem;
  display: grid;
  place-items: center;
  inline-size: 2.75rem;
  block-size: 2.75rem;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: var(--numen-hushed);
  cursor: pointer;
  transform: translateY(-50%);
}

.status-card__close:active {
  background: var(--numen-selection-match);
}

.status-card__open:focus-visible,
.status-card__close:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
}
</style>
