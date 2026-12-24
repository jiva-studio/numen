<script setup lang="ts">
/**
 * The mark of Numen in the middle of a plex, and what the plan gives as the notes connected to it. The notes come out of
 * the mark with their lines when it is mounted, and then drift a little; the end of a line in the middle stays under the
 * mark. With reduced motion they stand still.
 */
import { computed } from 'vue'
import { getPlanNotes, type BoughtPlan } from '../lib/planNotes'
import NumenMark from './NumenMark.vue'
import PlanBranch from './PlanBranch.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ plan: BoughtPlan }>()

/* --------------------------------- State ---------------------------------- */
const notes = computed(() => getPlanNotes(props.plan))
</script>

<template>
  <div class="plan-plex">
    <ul class="plan-plex__branches">
      <PlanBranch v-for="note in notes" :key="note.id" class="plan-plex__branch" :note="note" />
    </ul>
    <NumenMark class="plan-plex__mark" />
  </div>
</template>

<style scoped>
.plan-plex {
  position: relative;
  flex: none;
  align-self: center;
  inline-size: 100%;
  max-inline-size: 24rem;
  block-size: clamp(16rem, 44dvh, 24rem);
  margin-block-end: 2rem;
}

.plan-plex__branches {
  margin: 0;
  padding: 0;
  list-style: none;
}

/* A note with its line, as large as the plex, so it grows and drifts from the middle. */
.plan-plex__branch {
  position: absolute;
  inset: 0;
  animation:
    plan-plex-spread 900ms var(--numen-easing) backwards,
    plan-plex-drift 5200ms ease-in-out infinite;
}

.plan-plex__branch:nth-child(even) {
  animation-direction: normal, reverse;
}

.plan-plex__branch:nth-child(2) {
  animation-duration: 900ms, 5700ms;
}

.plan-plex__branch:nth-child(3) {
  animation-duration: 900ms, 6100ms;
}

.plan-plex__branch:nth-child(4) {
  animation-duration: 900ms, 6600ms;
}

.plan-plex__branch:nth-child(5) {
  animation-duration: 900ms, 7000ms;
}

.plan-plex__mark {
  position: absolute;
  inset: 0;
  margin: auto;
  scale: 0.8;
}

@keyframes plan-plex-spread {
  from {
    scale: 0;
  }
}

@keyframes plan-plex-drift {
  25% {
    translate: 0.25rem -0.1875rem;
  }

  50% {
    translate: -0.0625rem 0.25rem;
  }

  75% {
    translate: -0.25rem -0.125rem;
  }
}

@media (prefers-reduced-motion: reduce) {
  .plan-plex__branch {
    animation: none;
  }
}
</style>
