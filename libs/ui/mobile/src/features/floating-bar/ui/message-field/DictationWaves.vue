<script setup lang="ts">
/**
 * The sign of a running dictation, in the last row of its positioned parent: bars that start beside the button at the
 * right edge and run to the left, each as high as the voice was when it left. `getLevel` reads the loudness of the
 * voice, from 0 to 1. With reduced motion the bars stand still at the height of the level. It is decoration: the field
 * names the dictation for a screen reader.
 */
import { onBeforeUnmount, onMounted, useTemplateRef } from 'vue'
import { browserClock, type Clock } from '@numen/ui'
import { EMPTY_TRAIL, advanceTrail, getTrailBars, type WaveBox } from '../../lib/waves'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(defineProps<{ getLevel: () => number; clock?: Clock }>(), {
  clock: () => browserClock,
})

/* --------------------------------- State ---------------------------------- */
const canvas = useTemplateRef<HTMLCanvasElement>('canvas')
let box: WaveBox = { width: 0, height: 0 }
let trail = EMPTY_TRAIL
let frame: number | null = null
let advancedAt = 0
let observer: ResizeObserver | undefined

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  if (typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(([entry]) => {
    if (entry) onResize(entry.contentRect)
  })
  if (canvas.value) observer.observe(canvas.value)
})

onBeforeUnmount(() => {
  observer?.disconnect()
  cancelFrame()
})

/* -------------------------------- Handlers -------------------------------- */
function onResize({ width, height }: WaveBox): void {
  cancelFrame()
  box = { width, height }
  // A canvas that reduced motion hides has no size and draws no frame.
  if (!canvas.value || width === 0) return
  canvas.value.width = Math.round(width * globalThis.devicePixelRatio)
  canvas.value.height = Math.round(height * globalThis.devicePixelRatio)
  advancedAt = props.clock.now()
  onFrame()
}

function onFrame(): void {
  const now = props.clock.now()
  trail = advanceTrail(trail, props.getLevel(), now - advancedAt, box)
  advancedAt = now
  drawTrail()
  frame = props.clock.schedule(onFrame)
}

/* -------------------------------- Helpers --------------------------------- */
function cancelFrame(): void {
  if (frame !== null) props.clock.cancel(frame)
  frame = null
}

function drawTrail(): void {
  const context = canvas.value?.getContext('2d')
  if (!context) return
  const ratio = globalThis.devicePixelRatio
  context.setTransform(ratio, 0, 0, ratio, 0, 0)
  context.clearRect(0, 0, box.width, box.height)
  context.fillStyle = getComputedStyle(context.canvas).color
  context.beginPath()
  for (const { x, width, height } of getTrailBars(trail, box)) {
    context.roundRect(x, (box.height - height) / 2, width, height, width / 2)
  }
  context.fill()
}
</script>

<template>
  <span class="numen dictation-waves" aria-hidden="true">
    <canvas ref="canvas" class="dictation-waves__trail" />
    <span
      class="dictation-waves__still"
      :style="{ transform: `scaleY(${Math.max(0.06, getLevel() * 0.6)})` }"
    />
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
