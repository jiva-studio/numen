<script setup lang="ts">
/* --------------------------------- Props ---------------------------------- */
defineProps<{ before: string; appended: string; scrollTop: number }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ settled: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onAnimationEnd(): void {
  emit('settled')
}
</script>

<template>
  <span class="dictation-preview" aria-hidden="true">
    <span class="dictation-preview__line" :style="{ transform: `translateY(${-scrollTop}px)` }">
      <span v-text="before" />
      <span class="dictation-preview__appended" @animationend="onAnimationEnd">{{ appended }}</span>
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

.dictation-preview__appended {
  animation: numen-dictation-reveal var(--numen-motion) var(--numen-easing) both;
}

@keyframes numen-dictation-reveal {
  from {
    opacity: 0.35;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dictation-preview {
    display: none;
  }

  .dictation-preview__appended {
    animation: none;
  }
}
</style>
