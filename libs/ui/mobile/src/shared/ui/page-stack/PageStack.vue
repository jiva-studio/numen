<script setup lang="ts">
/**
 * Pages of a phone screen, one over another: a page opened slides in from the trailing edge over the one it leaves,
 * and Back slides it out again. The default slot is the page in front; `page` names it and `depth` is its depth in
 * the stack; a greater depth slides forward, a smaller one back. The `chrome` slot is drawn over every page and outside
 * them, so its contents, such as a floating Back, keep their place while the pages slide. With reduced motion the page
 * changes at once.
 */
import { ref, watch } from 'vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ page: string; depth: number }>()

/* --------------------------------- State ---------------------------------- */
const direction = ref<'forward' | 'back'>('forward')
watch(
  () => props.depth,
  (next, last) => {
    direction.value = next < last ? 'back' : 'forward'
  },
  { flush: 'sync' },
)
</script>

<template>
  <div class="numen page-stack">
    <Transition :name="`page-stack-${direction}`">
      <div :key="page" class="page-stack__page">
        <slot />
      </div>
    </Transition>
    <slot name="chrome" />
  </div>
</template>

<style scoped>
.page-stack {
  position: relative;
  block-size: 100%;
  overflow: hidden;
}

.page-stack__page {
  position: absolute;
  inset: 0;
  background: var(--numen-surface);
}

.page-stack-forward-enter-active,
.page-stack-forward-leave-active,
.page-stack-back-enter-active,
.page-stack-back-leave-active {
  transition:
    transform var(--numen-motion-page) var(--numen-easing-screen),
    opacity var(--numen-motion-page) var(--numen-easing-screen);
}

.page-stack-forward-enter-active,
.page-stack-back-leave-active {
  z-index: 1;
  box-shadow: var(--numen-panel-shadow);
}

.page-stack-forward-enter-from,
.page-stack-back-leave-to {
  transform: translateX(100%);
}

.page-stack-forward-leave-to,
.page-stack-back-enter-from {
  opacity: 0.6;
  transform: translateX(-30%);
}

@media (prefers-reduced-motion: reduce) {
  .page-stack-forward-enter-active,
  .page-stack-forward-leave-active,
  .page-stack-back-enter-active,
  .page-stack-back-leave-active {
    transition: none;
  }
}
</style>
