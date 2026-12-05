<script setup lang="ts">
/**
 * A label for the hovered item, displayed beside it. It follows the pointer and
 * never captures it. It is drawn in the top layer, so it covers a panel that is in the
 * top layer too.
 *
 * It is placed on the far side of the item it describes, uses the near side
 * where the far side has no free space, and is clamped inside the edge where
 * neither has free space.
 */
import { computed, onMounted, ref, useTemplateRef, watch } from 'vue'

import { measureRect } from '@/shared/api/dom'
import { browserViewport, type Viewport } from '@/shared/api/viewport'
import { getAdjacentPlace, type Box } from '@/shared/lib/dom/place'
import type { Size } from '@/shared/lib/math/geometry'
import { useFreeSpace } from '@/shared/model/viewport'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{
    at: Box
    viewport?: Viewport
    margin?: number
    gap?: number
    side?: 'beside' | 'below'
  }>(),
  { viewport: () => browserViewport, margin: 8, gap: 8, side: 'beside' },
)

/* ---------------------------------- State --------------------------------- */
const root = useTemplateRef<HTMLElement>('root')

/** Its own size, which is available only from the rendered element. Placement is computed from it. */
const size = ref<Size>({ width: 0, height: 0 })

/** The area to stay inside, measured again whenever it changes. */
const { room } = useFreeSpace(props.viewport, measure)

/**
 * Horizontally, it is placed beside the item it describes. Vertically, it
 * starts where that item starts, and folds up from there at the bottom of the
 * window. Placed below, it is centred under the item, goes above where the bottom has no free space, and is
 * clamped inside the edges.
 */
const tooltipPosition = computed(() =>
  props.side === 'below' ? getBelowPosition() : getBesidePosition(),
)

const tooltipStyle = computed(() => ({
  maxInlineSize: `${Math.max(0, room.value.width - 2 * props.margin)}px`,
  insetInlineStart: `${tooltipPosition.value.x}px`,
  insetBlockStart: `${tooltipPosition.value.y}px`,
}))

/* ---------------------------------- Hooks --------------------------------- */
onMounted(() => {
  if (typeof root.value?.showPopover === 'function') root.value.showPopover()
  measure()
})

// Measured again once the drawing has caught up with the thing it is about.
watch([() => props.at, room], measure, { flush: 'post' })

/* --------------------------------- Helpers -------------------------------- */
function measure(): void {
  const box = measureRect(root.value)
  if (box) size.value = { width: box.width, height: box.height }
}

function getBelowPosition(): { x: number; y: number } {
  const centred = props.at.x + (props.at.width - size.value.width) / 2
  const end = room.value.width - props.margin - size.value.width
  return {
    x: Math.max(props.margin, Math.min(centred, end)),
    y: getAdjacentPlace({
      from: props.at.y,
      to: props.at.y + props.at.height,
      size: size.value.height,
      room: room.value.height,
      margin: props.margin,
      gap: props.gap,
    }),
  }
}

function getBesidePosition(): { x: number; y: number } {
  return {
    x: getAdjacentPlace({
      from: props.at.x,
      to: props.at.x + props.at.width,
      size: size.value.width,
      room: room.value.width,
      margin: props.margin,
      gap: props.gap,
    }),
    y: getAdjacentPlace({
      from: props.at.y,
      to: props.at.y,
      size: size.value.height,
      room: room.value.height,
      margin: props.margin,
      gap: 0,
    }),
  }
}
</script>

<template>
  <aside ref="root" popover="manual" class="tooltip" role="tooltip" :style="tooltipStyle">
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
