<script setup lang="ts">
/**
 * The real plex of the Plex plugin over a small invented garden, drawn with the line thickness, the animation length
 * and the pills the settings hold. When the animation length changes, the focus moves to the next note, so
 * the move is seen at the new length.
 */
import { computed, onBeforeUnmount, ref, watch, type Component } from 'vue'

type PlexNode = { id: string; title: string; relation: string }
type PlexGraph = { nodes: PlexNode[]; edges: { from: string; to: string }[] }

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ setting: string; values: Readonly<Record<string, unknown>> }>()

const [Plex] = Object.values(
  import.meta.glob<Component>('../../../../../../../plugins/views-plex-graph/frontend/ui/Plex.vue', {
    eager: true,
    import: 'default',
  }),
)

const NOTES = ['Garden', 'Soil', 'Roses', 'Herbs', 'Compost', 'Seeds']
const RELATIONS = ['parent', 'child', 'child', 'jump', 'sibling']

/* --------------------------------- State ---------------------------------- */
const focus = ref(0)
const graph = computed<PlexGraph>(() => {
  const order = [...NOTES.slice(focus.value), ...NOTES.slice(0, focus.value)]
  const [center = 'Garden', ...around] = order
  return {
    nodes: [
      { id: center, title: center, relation: 'focus' },
      ...around.map((title, index) => ({ id: title, title, relation: RELATIONS[index] ?? 'child' })),
    ],
    edges: around.map((title, index) =>
      RELATIONS[index] === 'parent' ? { from: title, to: center } : { from: center, to: title },
    ),
  }
})
const look = computed(() => ({
  lineWidth: Number(props.values['md.numen.views.plex.graph/lineThickness'] ?? 2),
  duration: Number(props.values['md.numen.views.plex.graph/animationLength'] ?? 420),
  showPills: props.values['md.numen.views.plex.graph/showPills'] !== false,
}))

let timer: ReturnType<typeof setTimeout> | undefined
watch(
  () => look.value.duration,
  () => {
    clearTimeout(timer)
    timer = setTimeout(() => {
      focus.value = (focus.value + 1) % NOTES.length
    }, 250)
  },
)
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <div class="plex-preview">
    <component
      :is="Plex"
      :graph="graph"
      :look="look"
      :drag="{ creatable: [] }"
    />
  </div>
</template>

<style scoped>
.plex-preview {
  /* On a short screen it is lower, so the sheet fits without scrolling. */
  flex: none;
  block-size: min(14rem, max(8rem, 100dvh - 34rem));
  margin-block-end: 0.25rem;
  overflow: hidden;
  border-radius: var(--numen-radius-sheet-row);
  background: var(--numen-surface);
}
</style>
