<script setup lang="ts">
/**
 * A row of full screens, one in force, like the desktops of a computer. When
 * another screen is put in force, the screen leaving shrinks into a rounded
 * card, both slide, and the screen arriving grows back to the full screen. A
 * swipe across sideways goes to the neighbouring screen when `isSwipeable`.
 * The screens out of force are out of reach. The content of each screen is
 * the slot named by its id.
 */
import { computed, ref, watch } from 'vue'
import { getSwipeStep } from '@/shared/lib/gesture'
import { getNeighbour, getScreenMotion } from '../lib/motion'
import type { SwitchScreen } from '../types'

const props = withDefaults(
  defineProps<{
    screens: readonly SwitchScreen[]
    isSwipeable?: boolean
  }>(),
  { isSwipeable: true },
)

const current = defineModel<string>({ default: '' })

const previous = ref(current.value)
const hasMoved = ref(false)
let start: { x: number; y: number } | null = null

const position = computed(() => ({
  current: getIndex(current.value),
  previous: getIndex(previous.value),
  hasMoved: hasMoved.value,
}))

const motions = computed(() =>
  props.screens.map((_, index) => getScreenMotion(index, position.value)),
)

watch(current, (_, before) => {
  previous.value = before
  hasMoved.value = true
})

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

function getIndex(id: string): number {
  return props.screens.findIndex((one) => one.id === id)
}
</script>

<template>
  <div
    class="numen screen-switch"
    :class="{ 'screen-switch--swipeable': isSwipeable }"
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
  position: absolute;
  inset: 0;
  overflow: hidden;
  background: var(--numen-surface);
  box-shadow:
    0 0 0 0.0625rem var(--numen-rule),
    var(--numen-panel-shadow);
  animation-duration: var(--numen-motion-screen);
  animation-timing-function: linear;
  animation-fill-mode: both;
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
  border-radius: var(--numen-radius-screen);
  pointer-events: none;
}

.screen-switch--hidden-left,
.screen-switch--out-left {
  transform: translateX(-104%) scale(0.88);
}

.screen-switch--hidden-right,
.screen-switch--out-right {
  transform: translateX(104%) scale(0.88);
}

.screen-switch--in-left {
  animation-name: screen-in-left;
}

.screen-switch--in-right {
  animation-name: screen-in-right;
}

.screen-switch--out-left {
  animation-name: screen-out-left;
}

.screen-switch--out-right {
  animation-name: screen-out-right;
}

@keyframes screen-out-left {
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
    transform: translateX(-104%) scale(0.88);
  }
}

@keyframes screen-out-right {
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
    transform: translateX(104%) scale(0.88);
  }
}

@keyframes screen-in-left {
  0%,
  22% {
    border-radius: var(--numen-radius-screen);
    transform: translateX(-104%) scale(0.88);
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

@keyframes screen-in-right {
  0%,
  22% {
    border-radius: var(--numen-radius-screen);
    transform: translateX(104%) scale(0.88);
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
  .screen-switch__screen {
    animation: none;
  }
}
</style>
