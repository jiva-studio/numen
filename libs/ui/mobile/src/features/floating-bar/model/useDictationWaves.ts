import { computed, onBeforeUnmount, onMounted, type Ref } from 'vue'
import type { Clock } from '@numen/ui'
import {
  EMPTY_TRAIL,
  TALLEST,
  advanceTrail,
  getTrailBars,
  type WaveBox,
  type WaveTrail,
} from '../lib/waves'

/** The height of a wave in silence, in parts of the height of the box. */
const LOWEST = 0.06

/** Where the waves read the loudness, from 0 to 1, and the time of a frame. */
interface WaveSources {
  readonly getLevel: () => number
  readonly clock: Clock
}

function drawTrail(canvas: HTMLCanvasElement, trail: WaveTrail, box: WaveBox): void {
  const context = canvas.getContext('2d')
  if (!context) return
  const ratio = globalThis.devicePixelRatio
  context.setTransform(ratio, 0, 0, ratio, 0, 0)
  context.clearRect(0, 0, box.width, box.height)
  context.fillStyle = getComputedStyle(canvas).color
  context.beginPath()
  for (const { x, width, height } of getTrailBars(trail, box)) {
    context.roundRect(x, (box.height - height) / 2, width, height, width / 2)
  }
  context.fill()
}

/**
 * Draws the waves of a dictation in a canvas frame by frame for as long as it is mounted. A canvas with no size, such
 * as one that reduced motion hides, draws no frame. Returns the height of the waves that stand still, in parts of the
 * height of the box.
 */
export function useDictationWaves(
  canvas: Readonly<Ref<HTMLCanvasElement | null>>,
  sources: WaveSources,
) {
  const stillHeight = computed(() => Math.max(LOWEST, sources.getLevel() * TALLEST))
  let box: WaveBox = { width: 0, height: 0 }
  let trail = EMPTY_TRAIL
  let frame: number | null = null
  let advancedAt = 0
  let observer: ResizeObserver | undefined

  function cancelFrame(): void {
    if (frame !== null) sources.clock.cancel(frame)
    frame = null
  }

  function onFrame(): void {
    if (!canvas.value) return
    const now = sources.clock.now()
    trail = advanceTrail(trail, sources.getLevel(), now - advancedAt, box)
    advancedAt = now
    drawTrail(canvas.value, trail, box)
    frame = sources.clock.schedule(onFrame)
  }

  function onResize({ width, height }: WaveBox): void {
    cancelFrame()
    box = { width, height }
    if (!canvas.value || width === 0) return
    canvas.value.width = Math.round(width * globalThis.devicePixelRatio)
    canvas.value.height = Math.round(height * globalThis.devicePixelRatio)
    advancedAt = sources.clock.now()
    onFrame()
  }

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

  return { stillHeight }
}
