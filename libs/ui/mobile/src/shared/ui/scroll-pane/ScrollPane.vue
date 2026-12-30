<script setup lang="ts">
import { onMounted, useTemplateRef, watch } from 'vue'
import { useScrollEdges } from './useScrollEdges'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ offset?: number | undefined }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ scroll: [offset: number] }>()

/* --------------------------------- State ---------------------------------- */
const viewport = useTemplateRef<HTMLElement>('viewport')
const content = useTemplateRef<HTMLElement>('content')
const { edges, updateEdges } = useScrollEdges(viewport, content)

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  if (!viewport.value) return
  viewport.value.scrollTop = props.offset ?? 0
  updateEdges()
})
watch(
  () => props.offset,
  (offset) => {
    if (viewport.value && offset !== undefined) viewport.value.scrollTop = offset
  },
  { flush: 'post' },
)

/* -------------------------------- Handlers -------------------------------- */
function onScroll(): void {
  updateEdges()
  if (viewport.value) emit('scroll', viewport.value.scrollTop)
}
</script>

<template>
  <div class="scroll-pane">
    <slot name="head" />
    <div
      ref="viewport"
      class="scroll-pane__viewport scroll-fade-numen"
      :data-earlier="edges.hasEarlier || undefined"
      :data-later="edges.hasLater || undefined"
      @scroll="onScroll"
    >
      <div ref="content" class="scroll-pane__content"><slot /></div>
    </div>
    <slot name="foot" />
  </div>
</template>

<style scoped>
.scroll-pane {
  display: flex;
  flex-direction: column;
  min-block-size: 0;
  overflow: hidden;
}

.scroll-pane__viewport {
  display: flex;
  flex: auto;
  flex-direction: column;
  min-block-size: 0;
  overflow-y: auto;
  touch-action: pan-y;
  overscroll-behavior: contain;
}

.scroll-pane__content {
  display: flex;
  flex: 1 0 auto;
  flex-direction: column;
}
</style>
