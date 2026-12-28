<script setup lang="ts">
/** The text of a message field that has just been emptied, fading out where it stood. */
import type { ClearedText } from '../../model/useClearedText'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ cleared: ClearedText }>()
</script>

<template>
  <div class="cleared-text" aria-hidden="true">
    <div
      class="cleared-text__area scroll-fade-numen"
      :data-earlier="cleared.edges.hasEarlier || undefined"
      :data-later="cleared.edges.hasLater || undefined"
      :style="{
        insetInlineStart: `${cleared.place.left}px`,
        insetBlockEnd: `${cleared.bottom}px`,
        inlineSize: `${cleared.place.width}px`,
        blockSize: `${cleared.place.height}px`,
      }"
    >
      <div :style="{ transform: `translateY(${-cleared.scrollTop}px)` }" v-text="cleared.text" />
    </div>
  </div>
</template>

<style scoped>
.cleared-text {
  position: absolute;
  inset: 0;
  overflow: hidden;
  border-radius: inherit;
  pointer-events: none;
  animation: numen-cleared-text var(--numen-motion) ease-out both;
}

.cleared-text__area {
  position: absolute;
  overflow: hidden;
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-phone-line);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

@keyframes numen-cleared-text {
  to {
    opacity: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .cleared-text {
    display: none;
  }
}
</style>
