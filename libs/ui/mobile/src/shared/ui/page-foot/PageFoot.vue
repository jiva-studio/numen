<script setup lang="ts">
/**
 * The floating foot of a screen of pages: Back on the left and, beside it, the actions of the page in front, each a
 * pill with its text or a round button with only its icon, over a fade into the page. A page has no buttons of its
 * own: Back is how a page is left without doing anything. The foot stands outside the pages, so Back stays in place
 * while they slide under it; only the actions come and go with their page.
 */
import { computed } from 'vue'
import { ChevronLeft } from '@lucide/vue'
import { FloatingButton } from '../floating-button'
import type { FootAction } from './PageFoot.types'
import PageFootActions from './PageFootActions.vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<{ backLabel: string; actions?: readonly FootAction[] }>(), {
  actions: () => [],
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ back: []; act: [id: string] }>()

/* --------------------------------- State ---------------------------------- */
const actionsKey = computed(() => props.actions.map((one) => one.id).join(' '))
</script>

<template>
  <div class="numen page-foot">
    <FloatingButton :label="backLabel" @click="emit('back')">
      <ChevronLeft :size="22" aria-hidden="true" />
    </FloatingButton>
    <Transition name="page-foot-action">
      <PageFootActions
        v-if="actions.length > 0"
        :key="actionsKey"
        :actions="actions"
        @act="emit('act', $event)"
      />
    </Transition>
  </div>
</template>

<style scoped>
.page-foot {
  position: absolute;
  z-index: 2;
  inset-inline: 0;
  inset-block-end: 0;
  display: flex;
  gap: 0.75rem;
  padding: var(--numen-float-fade) 1rem var(--numen-float-bottom);
  background: linear-gradient(transparent, var(--numen-surface) 60%);
  pointer-events: none;
}

.page-foot > * {
  pointer-events: auto;
}

/* The actions of a page come and go with their page, in step with the slide. */
.page-foot-action-enter-active,
.page-foot-action-leave-active {
  transition:
    opacity var(--numen-motion-page) var(--numen-easing-screen),
    transform var(--numen-motion-page) var(--numen-easing-screen);
}

.page-foot-action-enter-from,
.page-foot-action-leave-to {
  opacity: 0;
  transform: translateX(1.5rem) scale(0.92);
}

.page-foot-action-leave-active {
  position: absolute;
  inset-inline-start: calc(1rem + var(--numen-float-size) + 0.75rem);
}

@media (prefers-reduced-motion: reduce) {
  .page-foot-action-enter-active,
  .page-foot-action-leave-active {
    transition: none;
  }
}
</style>
