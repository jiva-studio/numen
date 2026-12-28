<script setup lang="ts">
/**
 * The words a dictation has heard, drawn over the message field: new ones appear letter by letter. `lastId` is the id
 * of the letter or the word whose animation ends last. `grow` gives the height of the lines that have begun to
 * appear, or nothing once all have.
 */
import { useTemplateRef } from 'vue'
import { browserTimer } from '@/shared/api/timer'
import { DICTATION_PACE } from '../../lib/letters'
import type { PreviewPart } from '../../lib/preview'
import { useTypedLines } from '../../model/useTypedLines'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  parts: readonly PreviewPart[]
  lastId: number
  scrollTop: number
  isWide: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ settled: []; grow: [height: number | undefined] }>()

/* ---------------------------------- State ---------------------------------- */
const line = useTemplateRef<HTMLElement>('line')
useTypedLines(line, {
  getParts: () => props.parts,
  isWide: () => props.isWide,
  timer: browserTimer,
  grow: (height) => emit('grow', height),
})

const letterFade = `${DICTATION_PACE.letterFade}ms`
const revisionFade = `${DICTATION_PACE.revisionFade}ms`

/* -------------------------------- Handlers -------------------------------- */
function onAnimationEnd(id: number): void {
  if (id === props.lastId) emit('settled')
}
</script>

<template>
  <span class="dictation-preview" aria-hidden="true">
    <span
      ref="line"
      class="dictation-preview__line"
      :style="{ transform: `translateY(${-scrollTop}px)` }"
    >
      <span
        v-for="part in parts"
        :key="part.key"
        :class="{ 'dictation-preview__revised': part.isRevised }"
        @animationend.self="onAnimationEnd(part.id)"
      >
        <span
          v-for="{ id, text, delay } in part.letters"
          :key="id"
          :class="{ 'dictation-preview__letter': delay !== undefined }"
          :style="{ animationDelay: delay === undefined ? undefined : `${delay}ms` }"
          @animationend="onAnimationEnd(id)"
          v-text="text"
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
  animation: numen-dictation-type v-bind(letterFade) ease-out both;
}

.dictation-preview__revised {
  animation: numen-dictation-revise v-bind(revisionFade) ease-out both;
}

@keyframes numen-dictation-type {
  from {
    opacity: 0;
  }
}

@keyframes numen-dictation-revise {
  from {
    opacity: 0.4;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dictation-preview {
    display: none;
  }

  .dictation-preview__letter,
  .dictation-preview__revised {
    animation: none;
  }
}
</style>
