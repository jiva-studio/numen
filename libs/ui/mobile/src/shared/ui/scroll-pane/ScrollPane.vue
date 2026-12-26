<script setup lang="ts">
import { onMounted, onScopeDispose, ref, useTemplateRef, watch } from 'vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ offset?: number | undefined }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ scroll: [offset: number] }>()

/* --------------------------------- State ---------------------------------- */
const viewport = useTemplateRef<HTMLElement>('viewport')
const content = useTemplateRef<HTMLElement>('content')
const hasEarlier = ref(false)
const hasLater = ref(false)
let observer: ResizeObserver | undefined

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  const area = viewport.value
  if (!area || !content.value) return
  area.scrollTop = props.offset ?? 0
  updateEdges()
  if (typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(updateEdges)
  observer.observe(area)
  observer.observe(content.value)
})
watch(
  () => props.offset,
  (offset) => {
    if (viewport.value && offset !== undefined) viewport.value.scrollTop = offset
  },
  { flush: 'post' },
)
onScopeDispose(() => observer?.disconnect())

/* -------------------------------- Handlers -------------------------------- */
function onScroll(): void {
  updateEdges()
  if (viewport.value) emit('scroll', viewport.value.scrollTop)
}

/* -------------------------------- Helpers --------------------------------- */
function updateEdges(): void {
  const area = viewport.value
  if (!area) return
  hasEarlier.value = area.scrollTop > 0
  hasLater.value = area.scrollTop + area.clientHeight < area.scrollHeight - 1
}
</script>

<template>
  <div class="scroll-pane">
    <slot name="head" />
    <div
      ref="viewport"
      class="scroll-pane__viewport"
      :class="{
        'scroll-pane__viewport--earlier': hasEarlier,
        'scroll-pane__viewport--later': hasLater,
      }"
      @scroll="onScroll"
    >
      <div ref="content" class="scroll-pane__content"><slot /></div>
    </div>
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
  --top: 0px;
  --bottom: 0px;
  display: flex;
  flex: auto;
  flex-direction: column;
  min-block-size: 0;
  overflow-y: auto;
  touch-action: pan-y;
  overscroll-behavior: contain;
  mask-image: linear-gradient(
    transparent,
    currentcolor var(--top) calc(100% - var(--bottom)),
    transparent
  );
}

.scroll-pane__content {
  display: flex;
  flex: 1 0 auto;
  flex-direction: column;
}

.scroll-pane__viewport--earlier {
  --top: 1.25rem;
}

.scroll-pane__viewport--later {
  --bottom: 1.25rem;
}
</style>
