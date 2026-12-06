<script setup lang="ts">
/**
 * The lines a gesture, a pending reach or a dragged item draws over the notes. They follow the
 * pointer, so they are drawn here and the notes around them are not redrawn with them.
 */
import { computed } from 'vue'
import PlexThread from './PlexThread.vue'
import { DEFAULT_WORDING, type PlexWording, type PlexReach } from './props'
import type { PlexFrame } from '../../../lib/layout/frame'
import { getDraggedShape, getPendingThread, getReachGhost, getReachThread } from './threads'
import { useFieldSize } from '../../model/sizing/fieldSize'

const props = withDefaults(
  defineProps<{
    frame: PlexFrame
    viewport: { width: number; height: number }
    curvature?: number | undefined
    showPills?: boolean
    wording?: PlexWording
    reach?: Partial<PlexReach>
  }>(),
  { showPills: true, wording: () => DEFAULT_WORDING, reach: () => ({}) },
)

const fieldSize = useFieldSize()

const threadOptions = computed(() => ({
  curvature: props.curvature,
  hasPill: props.showPills,
  viewportWidth: props.viewport.width,
}))

const thread = computed(() =>
  getReachThread(
    props.frame,
    props.reach.gesture?.from.value ?? null,
    props.reach.gesture?.at.value ?? null,
    threadOptions.value,
  ),
)

const pendingThread = computed(() =>
  getPendingThread(props.frame, {
    from: props.reach.pending?.from ?? null,
    position: props.reach.pending?.at ?? null,
    viewport: props.viewport,
    ...threadOptions.value,
  }),
)

const ghost = computed(() =>
  getReachGhost(props.reach.gesture?.outcome.value ?? null, props.reach.gesture?.at.value ?? null, {
    getRelationName: props.wording.getRelationName,
    nodeSize: fieldSize.value,
  }),
)

const dragging = computed(() =>
  getDraggedShape(
    props.frame,
    {
      relation: props.reach.dragging?.relation.value ?? null,
      to: props.reach.dragging?.at.value ?? null,
    },
    {
      dropName: props.wording.dropName,
      nodeSize: fieldSize.value,
      curvature: props.curvature,
    },
  ),
)
</script>

<template>
  <PlexThread v-if="thread" class="plex__reach" :d="thread" :ghost="ghost" />

  <PlexThread v-if="pendingThread" class="plex__pending" :d="pendingThread" />

  <PlexThread v-if="dragging" class="plex__dragged" :d="dragging.thread" :ghost="dragging.ghost" />
</template>

<style scoped>
.plex__reach,
.plex__pending,
.plex__dragged {
  pointer-events: none;
}
</style>
