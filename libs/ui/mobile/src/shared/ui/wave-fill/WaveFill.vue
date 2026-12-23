<script setup lang="ts">
/**
 * A ground that fills its positioned parent from the bottom to a percent, with two slow waves as its surface; from 75
 * percent it takes the warning colour. It is decoration: the parent clips it, draws the amount in words over it and
 * names it for a screen reader. With `isRising` it comes up from the bottom to the percent when it is mounted. With
 * reduced motion the waves stand still and it does not rise.
 */
import { computed } from 'vue'
import { WAVE_BOX, getWaveView } from './waveView'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ percent: number; isRising?: boolean }>()

/* --------------------------------- State ---------------------------------- */
const view = computed(() => getWaveView(props.percent))
</script>

<template>
  <span
    class="numen wave-fill"
    :class="{ 'wave-fill--high': view.isHigh, 'wave-fill--rising': isRising }"
    aria-hidden="true"
  >
    <svg
      v-for="layer in ['back', 'front']"
      :key="layer"
      class="wave-fill__wave"
      :class="`wave-fill__wave--${layer}`"
      :viewBox="WAVE_BOX"
      preserveAspectRatio="none"
    >
      <path :d="view.path" :style="{ '--wave-fill-top': view.top }" />
    </svg>
  </span>
</template>

<style scoped>
.wave-fill {
  position: absolute;
  inset: 0;
  overflow: hidden;
  border-radius: inherit;
  color: var(--numen-accent);
  pointer-events: none;
}

.wave-fill--high {
  color: var(--numen-alarm);
}

.wave-fill__wave {
  position: absolute;
  inset-block: 0;
  left: 0;
  inline-size: 200%;
  max-inline-size: none;
  block-size: 100%;
  fill: currentcolor;
  animation: wave-fill-move var(--numen-motion-wave) linear infinite;
}

.wave-fill__wave--back {
  opacity: var(--numen-opacity-wave-back);
  transform: translateX(-32%);
  animation-duration: var(--numen-motion-wave-back);
  animation-delay: calc(-0.64 * var(--numen-motion-wave-back));
}

.wave-fill__wave--front {
  opacity: var(--numen-opacity-wave-front);
}

@keyframes wave-fill-move {
  from {
    transform: translateX(0);
  }

  to {
    transform: translateX(-50%);
  }
}

.wave-fill--rising path {
  transform-box: view-box;
  animation: wave-fill-rise var(--numen-motion-fill) var(--numen-easing);
}

@keyframes wave-fill-rise {
  from {
    transform: translateY(calc(var(--wave-fill-top) * 1%));
  }
}

@media (prefers-reduced-motion: reduce) {
  .wave-fill__wave,
  .wave-fill--rising path {
    animation: none;
  }
}
</style>
