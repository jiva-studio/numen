<script setup lang="ts">
import { computed } from 'vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ before: string; parts: readonly string[]; scrollTop: number }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ settled: [] }>()

/* --------------------------------- State ---------------------------------- */
const lastWord = computed(() => {
  let index = props.parts.length - 1
  while (index >= 0 && !props.parts[index]?.trim()) index--
  return index
})

/* -------------------------------- Handlers -------------------------------- */
function onAnimationEnd(index: number): void {
  if (index === lastWord.value) emit('settled')
}
</script>

<template>
  <span class="dictation-preview" aria-hidden="true">
    <span class="dictation-preview__line" :style="{ transform: `translateY(${-scrollTop}px)` }">
      <span v-text="before" />
      <span
        v-for="(part, index) in parts"
        :key="index"
        :class="{ 'dictation-preview__word': part.trim() }"
        :style="{ animationDelay: `${Math.min(index * 22, 154)}ms` }"
        @animationend="onAnimationEnd(index)"
        v-text="part"
      />
    </span>
  </span>
</template>

<style scoped>
.dictation-preview {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  color: var(--numen-ink);
}

.dictation-preview__line {
  display: block;
}

.dictation-preview__word {
  animation: numen-dictation-reveal var(--numen-motion) ease-out both;
}

@keyframes numen-dictation-reveal {
  from {
    opacity: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dictation-preview {
    display: none;
  }

  .dictation-preview__word {
    animation: none;
  }
}
</style>
