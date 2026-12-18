<script setup lang="ts">
/** The one notice of the screen, at its top: what went wrong, put away by a tap. Nothing is drawn without a text. */
import { X } from '@lucide/vue'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ text: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ dismiss: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onDismiss(): void {
  emit('dismiss')
}
</script>

<template>
  <div v-if="text" class="home-notice card-numen rise-numen" role="alert" data-testid="error">
    <p class="home-notice__text">{{ text }}</p>
    <button type="button" class="home-notice__close" :aria-label="WORDS.dismiss" @click="onDismiss">
      <X :size="18" aria-hidden="true" />
    </button>
  </div>
</template>

<style scoped>
.home-notice {
  position: absolute;
  z-index: var(--numen-lift-sheet);
  inset-inline: 0.75rem;
  inset-block-start: max(0.75rem, env(safe-area-inset-top));
  display: flex;
  gap: 0.5rem;
  align-items: flex-start;
  box-sizing: border-box;
  max-inline-size: calc(100% - 1.5rem);
  padding: 0.75rem 0.5rem 0.75rem 1rem;
  border-color: var(--numen-alarm);
  background: var(--numen-alarm-bg);
  color: var(--numen-alarm);
  font-size: var(--numen-phone-text);
}

.home-notice__text {
  flex: 1;
  min-inline-size: 0;
  margin: 0;
  padding-block: 0.375rem;
  line-height: var(--numen-line-height-relaxed);
  overflow-wrap: anywhere;
}

.home-notice__close {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: 2.75rem;
  block-size: 2.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--numen-radius-pill);
  background: transparent;
  color: inherit;
  cursor: pointer;
}

.home-notice__close:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
}
</style>
