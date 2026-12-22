<script setup lang="ts">
/** The words a dictation has just heard, drawn over the message field, appearing letter by letter. */
import { computed } from 'vue'
import { getTimedLetters } from '../../lib/letters'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  before: string
  parts: readonly string[]
  lastWord: number
  scrollTop: number
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ settled: [] }>()

/* ---------------------------------- State ---------------------------------- */
const words = computed(() => getTimedLetters(props.parts))

/* -------------------------------- Handlers -------------------------------- */
function onAnimationEnd(word: number, letter: number): void {
  if (word === props.lastWord && letter === (words.value[word]?.length ?? 0) - 1) emit('settled')
}
</script>

<template>
  <span class="dictation-preview" aria-hidden="true">
    <span class="dictation-preview__line" :style="{ transform: `translateY(${-scrollTop}px)` }">
      <span v-text="before" />
      <span
        v-for="(letters, word) in words"
        :key="word"
        :class="{ 'dictation-preview__word': parts[word]?.trim() }"
      >
        <span
          v-for="({ letter, delay }, index) in letters"
          :key="index"
          class="dictation-preview__letter"
          :style="{ animationDelay: `${delay}ms` }"
          @animationend="onAnimationEnd(word, index)"
          v-text="letter"
        />
      </span>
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

.dictation-preview__letter {
  animation: numen-dictation-reveal 140ms ease-out both;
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

  .dictation-preview__letter {
    animation: none;
  }
}
</style>
