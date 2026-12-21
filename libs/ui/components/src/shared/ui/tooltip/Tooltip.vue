<script setup lang="ts">
/**
 * A label for the hovered or focused item. It never captures the pointer. It is drawn in the top
 * layer, so it covers a panel that is in the top layer too.
 *
 * Raised by the pointer, it follows the pointer until it shows, and then stays where it showed.
 */
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'

import { measureRect, win } from '@/shared/api/dom'
import { browserViewport, type Viewport } from '@/shared/api/viewport'
import type { Position, Size } from '@/shared/lib/math/geometry'
import { useFreeSpace } from '@/shared/model/viewport'
import { getTooltipPosition, isBox, type TooltipAnchor } from './placement'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    at: TooltipAnchor
    viewport?: Viewport
    margin?: number
    gap?: number
  }>(),
  { viewport: () => browserViewport, margin: 8, gap: 8 },
)

/* ---------------------------------- State --------------------------------- */
const root = useTemplateRef<HTMLElement>('root')

/** Its own size, which is available only from the rendered element. Placement is computed from it. */
const size = ref<Size>({ width: 0, height: 0 })

/** Where the pointer has moved since the tooltip was raised, while it waits to show. */
const pointer = ref<Position | null>(null)

const isShown = ref(false)

/** The area to stay inside, measured again whenever it changes. */
const { room } = useFreeSpace(props.viewport, measure)

const tooltipPosition = computed(() =>
  getTooltipPosition({
    at: pointer.value ?? props.at,
    size: size.value,
    room: room.value,
    margin: props.margin,
    gap: props.gap,
  }),
)

const tooltipStyle = computed(() => ({
  maxInlineSize: `min(var(--numen-tooltip-width), ${Math.max(0, room.value.width - 2 * props.margin)}px)`,
  insetInlineStart: `${tooltipPosition.value.x}px`,
  insetBlockStart: `${tooltipPosition.value.y}px`,
}))

/* ---------------------------------- Hooks --------------------------------- */
onMounted(() => {
  if (typeof root.value?.showPopover === 'function') root.value.showPopover()
  measure()
  win.addEventListener('pointermove', onPointerMove, true)
})

onBeforeUnmount(() => win.removeEventListener('pointermove', onPointerMove, true))

watch(
  () => props.at,
  () => {
    pointer.value = null
  },
)

// Measured again once the drawing has caught up with the thing it is about.
watch([() => props.at, room], measure, { flush: 'post' })

/* -------------------------------- Handlers -------------------------------- */
function onPointerMove(event: PointerEvent): void {
  if (isShown.value || isBox(props.at)) return
  pointer.value = { x: event.clientX, y: event.clientY }
}

function onShow(): void {
  isShown.value = true
  win.removeEventListener('pointermove', onPointerMove, true)
}

/* --------------------------------- Helpers -------------------------------- */
function measure(): void {
  const box = measureRect(root.value)
  if (box) size.value = { width: box.width, height: box.height }
}
</script>

<template>
  <aside
    ref="root"
    popover="manual"
    class="tooltip"
    role="tooltip"
    :style="tooltipStyle"
    @animationstart="onShow"
  >
    <slot />
  </aside>
</template>

<style scoped>
.tooltip {
  position: fixed;
  inset: auto;
  margin: 0;
  overflow: visible;
  box-sizing: border-box;
  z-index: var(--numen-lift-tooltip);
  inline-size: max-content;
  overflow-wrap: anywhere;
  padding: var(--numen-inset);
  border: 1px solid var(--numen-rule);
  border-radius: var(--numen-radius);
  background: var(--numen-raised);
  color: var(--numen-ink);
  box-shadow: var(--numen-shadow-card);
  font-size: var(--numen-text-1);
  pointer-events: none;
  animation: tooltip-show var(--numen-motion-hover) var(--numen-easing) var(--numen-wait-tooltip)
    backwards;
}

@keyframes tooltip-show {
  from {
    opacity: 0;
  }
}
</style>
