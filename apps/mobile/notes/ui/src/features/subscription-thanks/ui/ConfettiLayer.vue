<script setup lang="ts">
/**
 * Confetti over its positioned parent: it flies once, takes no touch, and its pieces leave the page when the last one
 * has landed. With reduced motion there is none.
 */
import { useTemplateRef } from 'vue'
import type { ConfettiFlight } from '../lib/confetti'
import { useConfetti } from '../model/useConfetti'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ flight: ConfettiFlight; seed: number }>()

/* --------------------------------- State ---------------------------------- */
const layer = useTemplateRef<HTMLElement>('layer')
const elements = useTemplateRef<HTMLElement[]>('elements')
const { pieces } = useConfetti(layer, elements, props)
</script>

<template>
  <div ref="layer" class="confetti-layer" aria-hidden="true">
    <span
      v-for="piece in pieces"
      :key="piece.id"
      ref="elements"
      class="confetti-layer__piece"
      :class="[`confetti-layer__piece--${piece.shape}`, `confetti-layer__piece--${piece.color}`]"
    />
  </div>
</template>

<style scoped>
.confetti-layer {
  position: absolute;
  z-index: var(--numen-lift-sheet);
  inset: 0;
  overflow: hidden;
  pointer-events: none;
}

@media (prefers-reduced-motion: reduce) {
  .confetti-layer {
    display: none;
  }
}

.confetti-layer__piece {
  position: absolute;
  inset-block-start: 0;
  left: 0;
  background: currentcolor;
  will-change: transform;
}

.confetti-layer__piece--strip {
  inline-size: 0.375rem;
  block-size: 0.875rem;
  border-radius: 0.0625rem;
}

.confetti-layer__piece--pill {
  inline-size: 1rem;
  block-size: 0.5rem;
  border-radius: var(--numen-radius-pill);
}

.confetti-layer__piece--dot {
  inline-size: 0.5rem;
  block-size: 0.5rem;
  border-radius: 50%;
}

.confetti-layer__piece--accent {
  color: var(--numen-accent);
}

.confetti-layer__piece--parent {
  color: var(--numen-relation-parent);
}

.confetti-layer__piece--child {
  color: var(--numen-relation-child);
}

.confetti-layer__piece--jump {
  color: var(--numen-relation-jump);
}

.confetti-layer__piece--sibling {
  color: var(--numen-relation-sibling);
}

.confetti-layer__piece--reference {
  color: var(--numen-relation-reference);
}
</style>
