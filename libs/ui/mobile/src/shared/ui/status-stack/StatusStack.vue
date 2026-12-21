<script setup lang="ts">
/**
 * What does not work, as a stack: the first item in full with the edges of the next two under it, the way a phone
 * stacks notifications. A tap on a card always opens it; its close control dismisses it. With more than one, a
 * "+N more" control on the bottom edge of the stack spreads it in place into a list, and the same control, then Show less, gathers it
 * again; the cards slide apart and together and the stack's height follows, so what is below moves once, smoothly.
 * A dismissed card slides away and the others take their places. The caller orders the items, the worst first, and
 * keeps what was dismissed. With reduced motion nothing moves.
 */
import { computed, watch } from 'vue'
import StatusCard from './StatusCard.vue'
import type { StackedStatus } from './StatusStack.types'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  items: readonly StackedStatus[]
  closeLabel: string
  lessLabel: string
  getMoreLabel: (count: number) => string
}>()

const isSpread = defineModel<boolean>('spread', { default: false })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [id: string]; dismiss: [id: string] }>()

/* --------------------------------- State ---------------------------------- */
const hasMore = computed(() => props.items.length > 1)
const isOpen = computed(() => isSpread.value && hasMore.value)

watch(hasMore, (more) => {
  if (!more) isSpread.value = false
})
</script>

<template>
  <div
    class="numen status-stack"
    :class="{ 'status-stack--spread': isOpen, 'status-stack--more': hasMore }"
    :style="{ '--count': items.length }"
  >
    <TransitionGroup tag="div" name="status-stack" class="status-stack__pile">
      <StatusCard
        v-for="(item, index) in items"
        :key="item.id"
        class="status-stack__card"
        :class="{ 'status-stack__card--under': index > 0, 'status-stack__card--deep': index > 2 }"
        :style="{ '--i': index }"
        :inert="!isOpen && index > 0"
        :item="item"
        :detail="item.detail"
        :close-label="closeLabel"
        @open="emit('open', item.id)"
        @dismiss="emit('dismiss', item.id)"
      />
    </TransitionGroup>
    <button
      type="button"
      class="status-stack__more"
      :tabindex="hasMore ? undefined : -1"
      :aria-expanded="isOpen"
      @click="isSpread = !isSpread"
    >
      {{ isOpen ? lessLabel : getMoreLabel(Math.max(items.length - 1, 1)) }}
    </button>
  </div>
</template>

<style scoped>
.status-stack {
  --card: var(--numen-phone-status-card);
  --gap: 0.5rem;
  --edge: 0.5rem;

  position: relative;
  margin-block-end: 1.5rem;
  transition: margin var(--numen-motion-page) var(--numen-easing-screen);
}

.status-stack:has(.status-stack__pile:empty) {
  margin-block-end: 0;
}

/* The control is on the bottom edge of the stack, spread or not, and moves with that edge. */
.status-stack__more {
  position: absolute;
  z-index: 20;
  inset-block-end: 0;
  inset-inline-end: 1.25rem;
  min-block-size: 1.75rem;
  padding: 0.125rem 0.75rem;
  border: var(--numen-stroke) solid var(--numen-rule);
  border-radius: var(--numen-radius-pill);
  background: var(--numen-raised);
  color: var(--numen-ink);
  font: inherit;
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-semibold);
  cursor: pointer;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--numen-motion-page) var(--numen-easing-screen);
  -webkit-tap-highlight-color: transparent;
}

.status-stack--more .status-stack__more {
  opacity: 1;
  pointer-events: auto;
}

.status-stack__more:active {
  background: var(--numen-selection-match);
}

.status-stack__more:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: 0.125rem;
}

/* Gathered, the stack is one card tall with room for two edges; spread, it holds every card and the same room under them. */
.status-stack__pile {
  position: relative;
  block-size: calc(var(--card) + 2 * var(--edge));
  transition: block-size var(--numen-motion-page) var(--numen-easing-screen);
}

.status-stack__pile:empty {
  block-size: 0;
}

.status-stack--spread .status-stack__pile {
  block-size: calc(var(--count) * var(--card) + (var(--count) - 1) * var(--gap) + 2 * var(--edge));
}

.status-stack__card {
  position: absolute;
  z-index: calc(10 - var(--i));
  inset-inline: 0;
  inset-block-start: 0;
  transform: translateY(calc(min(var(--i), 2) * var(--edge))) scale(calc(1 - min(var(--i), 2) * 0.04));
  transform-origin: 50% 100%;
  transition:
    transform var(--numen-motion-page) var(--numen-easing-screen),
    translate var(--numen-motion-page) var(--numen-easing-screen),
    opacity var(--numen-motion-page) var(--numen-easing-screen);
}

/* Behind the first card only an edge shows; its words would show through the edge, so they are hidden. Which card is
   under is told by its place in the list, not in the page: a dismissed card stays in the page, words and all, while it
   slides away, and the card that takes its place shows its words at once. */
.status-stack:not(.status-stack--spread) .status-stack__card--under :deep(.status-card__open),
.status-stack:not(.status-stack--spread) .status-stack__card--under :deep(.status-card__close) {
  visibility: hidden;
}

.status-stack__card--deep {
  opacity: 0;
}

.status-stack--spread .status-stack__card {
  opacity: 1;
  transform: translateY(calc(var(--i) * (var(--card) + var(--gap))));
}

/* A dismissed card slides out to the side. */
.status-stack-leave-to {
  opacity: 0;
  translate: 40% 0;
}

.status-stack-enter-from {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .status-stack,
  .status-stack__more,
  .status-stack__pile,
  .status-stack__card {
    transition: none;
  }
}
</style>
