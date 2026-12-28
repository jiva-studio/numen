<script setup lang="ts">
/**
 * One thing that does not work, as a tinted card: the whole card is one button that opens it (unless it is static, when
 * nothing opens), and a close control at its end dismisses it. The title and the quieter line wrap and are shown in full.
 */
import { Info, X } from '@lucide/vue'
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
      <Info v-if="item.tone === 'info'" class="status-card__icon" :size="20" aria-hidden="true" />
      <span class="status-card__title">{{ item.title }}</span>
      <span v-if="detail" class="status-card__detail">{{ detail }}</span>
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
  display: grid;
  box-sizing: border-box;
  min-block-size: var(--numen-phone-status-card);
  border-radius: var(--numen-radius-sheet);
}

.status-card--alarm {
  background: var(--numen-phone-alarm-tint);
}

.status-card--info {
  background: var(--numen-raised);
}

.status-card--info .status-card__open {
  padding-inline-start: 2.875rem;
}

.status-card__icon {
  position: absolute;
  inset-inline-start: 1rem;
  inset-block-start: 0.875rem;
  color: var(--numen-hushed);
}

.status-card--caution {
  background: var(--numen-caution-bg);
}

/* The whole card is the button, so a press lights all of it. */
.status-card[inert] .status-card__open,
.status-card[inert] .status-card__close {
  visibility: hidden;
}

.status-card__open {
  display: flex;
  flex-direction: column;
  justify-content: center;
  box-sizing: border-box;
  min-inline-size: 0;
  padding: 0.75rem 2.75rem 0.75rem 1rem;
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
  overflow-wrap: anywhere;
  text-wrap: pretty;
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
