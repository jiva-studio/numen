<script setup lang="ts">
/**
 * The box of a message field that has just been cleared, over the box of one line that took its place. Its upper
 * edge goes down while its text stands still and fades out, all by transforms and opacity.
 */
import { onMounted, useTemplateRef } from 'vue'
import type { ClearedText } from '../../model/useClearedText'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ cleared: ClearedText }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ shrunk: [] }>()

/* --------------------------------- State ---------------------------------- */
const area = useTemplateRef<HTMLElement>('area')

/* --------------------------------- Hooks ---------------------------------- */
onMounted(() => {
  if (area.value) area.value.scrollTop = props.cleared.scrollTop
})

/* -------------------------------- Handlers -------------------------------- */
function onShrunk(): void {
  emit('shrunk')
}
</script>

<template>
  <div class="cleared-text" aria-hidden="true" :style="{ blockSize: `${cleared.boxHeight}px` }">
    <div class="cleared-text__box" @animationend.self="onShrunk">
      <div class="cleared-text__still">
        <div
          ref="area"
          class="cleared-text__area scroll-fade-numen"
          :class="{ 'cleared-text__area--over-row scroll-fade-row-numen': cleared.isOverRow }"
          :data-earlier="cleared.edges.hasEarlier || undefined"
          :data-later="cleared.edges.hasLater || undefined"
          :style="{
            insetInlineStart: `${cleared.place.left}px`,
            insetBlockStart: `${cleared.place.top}px`,
            inlineSize: `${cleared.place.width}px`,
            blockSize: `${cleared.place.height}px`,
          }"
          v-text="cleared.text"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.cleared-text {
  position: absolute;
  inset: auto -0.0625rem -0.0625rem;
  overflow: hidden;
  border-radius: inherit;
  pointer-events: none;
}

.cleared-text__box {
  position: absolute;
  inset: 0;
  overflow: hidden;
  border: 1px solid var(--numen-rule);
  border-radius: inherit;
  background: var(--numen-raised);
  animation: numen-cleared-box var(--numen-motion) ease both;
}

.cleared-text__still {
  position: absolute;
  inset: -0.0625rem;
  border: 1px solid transparent;
  animation: numen-cleared-text var(--numen-motion) ease both;
}

.cleared-text__area {
  position: absolute;
  box-sizing: border-box;
  overflow: hidden;
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-phone-line);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.cleared-text__area--over-row {
  padding-block-end: var(--numen-field-row);
}

@keyframes numen-cleared-box {
  to {
    transform: translateY(calc(100% - var(--numen-float-size)));
  }
}

@keyframes numen-cleared-text {
  to {
    opacity: 0;
    transform: translateY(calc(var(--numen-float-size) - 100%));
  }
}

/* An animation of no length still ends, which removes the box. */
@media (prefers-reduced-motion: reduce) {
  .cleared-text {
    visibility: hidden;
  }

  .cleared-text__box,
  .cleared-text__still {
    animation-duration: 0s;
  }
}
</style>
