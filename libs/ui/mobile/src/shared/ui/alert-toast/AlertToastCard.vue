<script setup lang="ts">
/**
 * The card of an alert toast: an icon, the title and the text. It follows a finger up or sideways, and a swipe far
 * enough emits `dismiss`; the leave transition `alert-toast-away` then moves it off the screen.
 */
import { watch } from 'vue'
import { CircleAlert } from '@lucide/vue'
import { useToastDrag } from './useToastDrag'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string; text: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ dismiss: [] }>()

/* --------------------------------- State ---------------------------------- */
const { isDragged, isAway, style, on } = useToastDrag()

/* --------------------------------- Hooks ---------------------------------- */
watch(
  isAway,
  (away) => {
    if (away) emit('dismiss')
  },
  // The leave transition starts from the offset of the drag, so that is rendered first.
  { flush: 'post' },
)
</script>

<template>
  <!-- An open sheet closes on a press outside of it, so the press does not leave the toast. -->
  <div
    class="alert-toast-card rise-numen"
    :class="{ 'alert-toast-card--dragged': isDragged }"
    :style="style"
    @pointerdown.stop="on.onDown"
    @pointermove="on.onMove"
    @pointerup="on.onUp"
    @pointercancel="on.onCancel"
    @mousedown.prevent
  >
    <CircleAlert class="alert-toast-card__icon" :size="20" aria-hidden="true" />
    <p class="alert-toast-card__line alert-toast-card__title">{{ title }}</p>
    <p v-if="text" class="alert-toast-card__line alert-toast-card__text">{{ text }}</p>
  </div>
</template>

<style scoped>
.alert-toast-card {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  column-gap: 0.625rem;
  align-content: center;
  box-sizing: border-box;
  min-block-size: var(--numen-phone-toast);
  padding: 0.75rem 1rem;
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-ink);
  box-shadow: var(--numen-shadow-card);
  color: var(--numen-raised);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height);
  pointer-events: auto;
  touch-action: none;
  user-select: none;
  transition: translate var(--numen-motion) var(--numen-easing);
}

.alert-toast-card--dragged {
  transition: none;
}

.alert-toast-away-leave-to {
  /* The inline style holds the offset of the drag. */
  translate: var(--toast-away) !important;
}

@media (prefers-reduced-motion: reduce) {
  .alert-toast-card {
    transition: none;
  }
}

.alert-toast-card__icon {
  align-self: center;
  color: var(--numen-phone-toast-alarm);
}

/* The icon stands beside both lines; beside a title alone it shares its one row. */
.alert-toast-card__icon:has(~ .alert-toast-card__text) {
  grid-row: 1 / span 2;
}

.alert-toast-card__line {
  overflow: hidden;
  margin: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.alert-toast-card__title {
  font-weight: var(--numen-weight-semibold);
}

.alert-toast-card__text {
  font-size: var(--numen-text-2);
  opacity: 0.8;
}
</style>
