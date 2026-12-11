<script setup lang="ts">
/**
 * One node group in the plex stack: the node itself and its widgets above and below.
 */
import PlexNodeView from './PlexNodeView.vue'
import PlexNodeWidgets from './PlexNodeWidgets.vue'
import type { PlexDrawnSlots, PlexNodeStackProps } from './props'

/* --------------------------------- Props ---------------------------------- */
defineProps<PlexNodeStackProps>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'widgets', side: 'above' | 'below', element: Element | null): void
  (event: 'ready', side: 'above' | 'below', isReady: boolean | null): void
}>()

defineSlots<PlexDrawnSlots>()

/* -------------------------------- Handlers -------------------------------- */
function onWidgets(side: 'above' | 'below', element: Element | null): void {
  emit('widgets', side, element)
}

function onReady(side: 'above' | 'below', isReady: boolean | null): void {
  emit('ready', side, isReady)
}
</script>

<template>
  <g class="plex__stack" :class="{ 'plex__stack--waiting': isWaiting }">
    <PlexNodeView
      v-if="!isWaiting"
      :ref="holdNode"
      :node="node"
      :gesture-role="gestureRole"
      :behavior="behavior"
      :has-pills="hasPills"
      :rest-height="nodeSize.height"
      :viewport-width="viewport.width"
      :attention="attention"
      :overlay="widgets.overlay"
      :path="widgets.path"
      :viewport="viewport"
      v-on="nodeHandlers"
    >
      <template v-if="$slots.icon" #icon>
        <slot name="icon" :node="node" />
      </template>
    </PlexNodeView>
    <PlexNodeWidgets
      v-for="side in ['above', 'below'] as const"
      :key="side"
      :node="node"
      :side="side"
      :entries="side === 'above' ? widgets.above : widgets.below"
      :path="widgets.path"
      :width="nodeSize.width"
      :clock="behavior.clock"
      @widgets="onWidgets(side, $event)"
      @ready="onReady(side, $event)"
    />
  </g>
</template>
