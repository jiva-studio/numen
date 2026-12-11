<script setup lang="ts">
/**
 * The lifted group of an open node, teleported over its neighbors.
 */
import { onBeforeUnmount, useTemplateRef, watch, type VNode } from 'vue'
import type { PlacedNode } from '../../../lib/layout/node'
import PlexNodeFace from './PlexNodeFace.vue'
import type { PlexNodeLiftedProps } from './props'

/* --------------------------------- Props ---------------------------------- */
defineProps<PlexNodeLiftedProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'reach', pointer: PointerEvent): void
  (event: 'ask'): void
  (event: 'lift-keydown', keyEvent: KeyboardEvent): void
  (event: 'lifted-change', element: SVGGElement | null): void
}>()

defineSlots<{
  default?(props: { node: PlacedNode }): VNode[]
}>()

/* --------------------------------- State ---------------------------------- */
const lifted = useTemplateRef<SVGGElement>('lifted')

/* --------------------------------- Hooks ---------------------------------- */
watch(
  lifted,
  (element) => {
    emit('lifted-change', element)
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  emit('lifted-change', null)
})

/* -------------------------------- Handlers -------------------------------- */
function onLiftKeyDown(event: KeyboardEvent): void {
  emit('lift-keydown', event)
}

function onReach(pointer: PointerEvent): void {
  emit('reach', pointer)
}

function onAsk(): void {
  emit('ask')
}
</script>

<template>
  <g
    ref="lifted"
    class="plex__lifted"
    :data-node="node.id"
    :style="hue"
    :transform="`translate(${node.x} ${node.y})`"
    :opacity="node.opacity"
    aria-hidden="true"
    :class="nodeClasses"
    @keydown="onLiftKeyDown"
    v-on="events"
  >
    <PlexNodeFace v-bind="face" is-lifted @reach="onReach" @ask="onAsk">
      <template v-if="$slots.default" #icon="{ node: drawn }">
        <slot :node="drawn" />
      </template>
    </PlexNodeFace>
  </g>
</template>
