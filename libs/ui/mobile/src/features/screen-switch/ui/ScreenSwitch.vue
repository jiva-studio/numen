<script setup lang="ts">
/**
 * A row of full screens, one in force, like the desktops of a computer. When
 * another screen is put in force, the panels slide using the selected motion. A
 * swipe across sideways goes to the neighbouring screen when `isSwipeable`.
 * The screens out of force are out of reach. The content of each screen is
 * the slot named by its id.
 */
import { computed, ref, watch } from 'vue'
import { getSwipeStep } from '@/shared/lib/gesture'
import { getNeighbour, getScreenMotion } from '../lib/motion'
import type { SwitchScreen } from '../types'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    screens: readonly SwitchScreen[]
    isSwipeable?: boolean
    motion?: 'staged' | 'standard' | 'simple'
  }>(),
  { isSwipeable: true, motion: 'staged' },
)

const current = defineModel<string>({ default: '' })

/* --------------------------------- State ---------------------------------- */
const previous = ref(current.value)
const hasMoved = ref(false)
const motion = ref(props.motion)
let start: { x: number; y: number } | null = null

const position = computed(() => ({
  current: getIndex(current.value),
  previous: getIndex(previous.value),
  hasMoved: hasMoved.value,
}))

const motions = computed(() =>
  props.screens.map((_, index) => getScreenMotion(index, position.value)),
)

/* --------------------------------- Hooks ---------------------------------- */
watch(current, (_, before) => {
  previous.value = before
  motion.value = props.motion
  hasMoved.value = true
})

/* -------------------------------- Handlers -------------------------------- */
function onPointerDown(event: PointerEvent): void {
  start = { x: event.clientX, y: event.clientY }
}

function onPointerUp(event: PointerEvent): void {
  const from = start
  start = null
  if (!from || !props.isSwipeable) return
  const step = getSwipeStep(event.clientX - from.x, event.clientY - from.y)
  const index = getNeighbour(position.value.current, step, props.screens.length)
  const screen = props.screens[index]
  if (screen && index !== position.value.current) current.value = screen.id
}

function onPointerCancel(): void {
  start = null
}

/* -------------------------------- Helpers --------------------------------- */
function getIndex(id: string): number {
  return props.screens.findIndex((one) => one.id === id)
}
</script>

<template>
  <div
    class="numen screen-switch"
    :class="[`screen-switch--${motion}`, { 'screen-switch--swipeable': isSwipeable }]"
    @pointerdown="onPointerDown"
    @pointerup="onPointerUp"
    @pointercancel="onPointerCancel"
  >
    <section
      v-for="(screen, index) in screens"
      :key="screen.id"
      class="screen-switch__screen"
      :class="`screen-switch--${motions[index]}`"
      :aria-label="screen.label"
      :aria-hidden="screen.id !== current"
      :inert="screen.id !== current || undefined"
    >
      <slot :name="screen.id" />
    </section>
  </div>
</template>

<style scoped>
.screen-switch {
  position: relative;
  overflow: hidden;
  inline-size: 100%;
  block-size: 100%;
  background: var(--numen-edge);
}

/* A sideways swipe is the switch's; the browser keeps only vertical panning. */
.screen-switch--swipeable {
  touch-action: pan-y;
}

.screen-switch__screen {
  --screen-radius: var(--numen-radius-screen);
  --screen-scale: 0.88;
  --screen-distance: 104%;
  --screen-duration: var(--numen-motion-screen);
  position: absolute;
  inset: 0;
  overflow: hidden;
  background: var(--numen-surface);
  box-shadow:
    0 0 0 0.0625rem var(--numen-rule),
    var(--numen-panel-shadow);
  animation-duration: var(--screen-duration);
  animation-timing-function: linear;
  animation-fill-mode: both;
}

.screen-switch--standard > .screen-switch__screen,
.screen-switch--simple > .screen-switch__screen {
  --screen-duration: var(--numen-motion-marker);
  animation-timing-function: var(--numen-easing-screen);
}

.screen-switch--simple > .screen-switch__screen {
  --screen-radius: 0;
  --screen-scale: 1;
  --screen-distance: 100%;
  box-shadow: none;
}

.screen-switch--shown,
.screen-switch--in-left,
.screen-switch--in-right {
  border-radius: 0;
  transform: none;
}

.screen-switch--hidden-left,
.screen-switch--out-left,
.screen-switch--hidden-right,
.screen-switch--out-right {
  border-radius: var(--screen-radius);
  pointer-events: none;
}

.screen-switch--hidden-left,
.screen-switch--out-left,
.screen-switch--in-left {
  --screen-offset: calc(-1 * var(--screen-distance));
}

.screen-switch--hidden-right,
.screen-switch--out-right,
.screen-switch--in-right {
  --screen-offset: var(--screen-distance);
}

.screen-switch--hidden-left,
.screen-switch--out-left,
.screen-switch--hidden-right,
.screen-switch--out-right {
  transform: translateX(var(--screen-offset)) scale(var(--screen-scale));
}

.screen-switch--in-left,
.screen-switch--in-right {
  animation-name: screen-in;
}

.screen-switch--out-left,
.screen-switch--out-right {
  animation-name: screen-out;
}

.screen-switch--standard > :is(.screen-switch--in-left, .screen-switch--in-right) {
  animation-name: screen-arrive;
}

.screen-switch--standard > :is(.screen-switch--out-left, .screen-switch--out-right) {
  animation-name: screen-leave;
}

.screen-switch--simple > :is(.screen-switch--in-left, .screen-switch--in-right) {
  animation-name: screen-slide-in;
}

.screen-switch--simple > :is(.screen-switch--out-left, .screen-switch--out-right) {
  animation-name: screen-slide-out;
}

@keyframes screen-arrive {
  from {
    border-radius: var(--screen-radius);
    transform: translateX(var(--screen-offset)) scale(var(--screen-scale));
  }
  to {
    border-radius: 0;
    transform: translateX(0) scale(1);
  }
}

@keyframes screen-leave {
  from {
    border-radius: 0;
    transform: translateX(0) scale(1);
  }
  to {
    border-radius: var(--screen-radius);
    transform: translateX(var(--screen-offset)) scale(var(--screen-scale));
  }
}

@keyframes screen-slide-in {
  from {
    transform: translateX(var(--screen-offset));
  }
  to {
    transform: translateX(0);
  }
}

@keyframes screen-slide-out {
  from {
    transform: translateX(0);
  }
  to {
    transform: translateX(var(--screen-offset));
  }
}

@keyframes screen-out {
  0% {
    border-radius: 0;
    transform: none;
    animation-timing-function: var(--numen-easing-screen);
  }
  22% {
    border-radius: var(--numen-radius-screen);
    transform: scale(0.88);
    animation-timing-function: var(--numen-easing-screen);
  }
  78%,
  100% {
    border-radius: var(--numen-radius-screen);
    transform: translateX(var(--screen-offset)) scale(0.88);
  }
}

@keyframes screen-in {
  0%,
  22% {
    border-radius: var(--numen-radius-screen);
    transform: translateX(var(--screen-offset)) scale(0.88);
    animation-timing-function: var(--numen-easing-screen);
  }
  78% {
    border-radius: var(--numen-radius-screen);
    transform: scale(0.88);
    animation-timing-function: var(--numen-easing-screen);
  }
  100% {
    border-radius: 0;
    transform: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .screen-switch > .screen-switch__screen {
    animation: none;
  }
}
</style>
