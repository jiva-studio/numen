<script setup lang="ts">
/**
 * The sign of a running dictation, in the last row of its positioned parent: bars that start beside the button at the
 * right edge and run to the left, each as high as the voice was when it left. `getLevel` reads the loudness of the
 * voice, from 0 to 1. With reduced motion the bars stand still at the height of the level. It is decoration: the field
 * names the dictation for a screen reader.
 */
import { useTemplateRef } from 'vue'
import { browserClock, type Clock } from '@numen/ui'
import { useDictationWaves } from '../../model/useDictationWaves'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{ getLevel?: (() => number) | undefined; clock?: Clock }>(),
  { getLevel: () => 0, clock: () => browserClock },
)

/* --------------------------------- State ---------------------------------- */
const canvas = useTemplateRef<HTMLCanvasElement>('canvas')
const { stillHeight } = useDictationWaves(canvas, props)
</script>

<template>
  <span class="numen dictation-waves" aria-hidden="true">
    <canvas ref="canvas" class="dictation-waves__trail" />
    <span class="dictation-waves__still" :style="{ transform: `scaleY(${stillHeight})` }" />
  </span>
</template>

<style scoped>
/* The trail starts beside the button and fades at both ends. */
.dictation-waves {
  position: absolute;
  inset-inline: 1.25rem 3.6875rem;
  inset-block-end: 0.4375rem;
  block-size: 2.5rem;
  color: var(--numen-ink);
  pointer-events: none;
  -webkit-mask-image: linear-gradient(
    to right,
    transparent,
    currentcolor 3rem calc(100% - 0.5rem),
    transparent
  );
  mask-image: linear-gradient(
    to right,
    transparent,
    currentcolor 3rem calc(100% - 0.5rem),
    transparent
  );
}

.dictation-waves__trail {
  display: block;
  inline-size: 100%;
  block-size: 100%;
}

.dictation-waves__still {
  display: none;
  block-size: 100%;
  background: repeating-linear-gradient(
    to left,
    transparent 0 0.15625rem,
    currentcolor 0.15625rem 0.3125rem
  );
}

@media (prefers-reduced-motion: reduce) {
  .dictation-waves__trail {
    display: none;
  }

  .dictation-waves__still {
    display: block;
  }
}
</style>
