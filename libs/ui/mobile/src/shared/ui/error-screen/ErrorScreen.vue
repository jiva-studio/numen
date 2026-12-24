<script setup lang="ts">
/**
 * A failure that leaves the application nothing to show: the whole screen, with a large icon on a tile, a title, the
 * reason and one action that tries again. While `isBusy` the action is off, so a second tap starts nothing.
 */
import { RotateCw } from '@lucide/vue'
import { FloatingButton } from '../floating-button'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title: string; text?: string; actionLabel: string; isBusy?: boolean }>(), {
  text: '',
  isBusy: false,
})

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onAct(): void {
  emit('act')
}
</script>

<template>
  <section class="numen error-screen" role="alert" :aria-label="title">
    <span v-if="$slots['icon']" class="error-screen__sticker" aria-hidden="true">
      <slot name="icon" />
    </span>
    <h1 class="error-screen__title">{{ title }}</h1>
    <p v-if="text" class="error-screen__text">{{ text }}</p>
    <FloatingButton
      class="error-screen__action"
      tone="accent"
      :text="actionLabel"
      :disabled="isBusy"
      @click="onAct"
    >
      <RotateCw :size="20" aria-hidden="true" />
    </FloatingButton>
  </section>
</template>

<style scoped>
.error-screen {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.75rem;
  box-sizing: border-box;
  min-block-size: 100%;
  padding: 2rem 2rem calc(var(--numen-float-bottom) + 2rem);
  background: var(--numen-surface);
  color: var(--numen-ink);
  font-size: var(--numen-phone-text);
  text-align: center;
}

/* A sticker: the icon on a tinted tile with a white edge, tilted a little off the line of the text. */
.error-screen__sticker {
  display: grid;
  place-items: center;
  inline-size: 7.5rem;
  block-size: 7.5rem;
  margin-block-end: 1.25rem;
  border: 0.3125rem solid var(--numen-raised);
  border-radius: 2.25rem;
  background: var(--numen-phone-alarm-tint);
  box-shadow: 0 0.75rem 2rem color-mix(in srgb, var(--numen-ink) 14%, transparent);
  color: var(--numen-alarm);
  rotate: -6deg;
}

.error-screen__sticker :slotted(svg) {
  inline-size: 3.75rem;
  block-size: 3.75rem;
  stroke-width: 1.75;
}

.error-screen__title {
  margin: 0;
  font-size: 1.5rem;
  font-weight: var(--numen-weight-semibold);
  line-height: var(--numen-line-height-snug);
  overflow-wrap: anywhere;
}

.error-screen__text {
  max-inline-size: 22rem;
  margin: 0;
  color: var(--numen-hushed);
  line-height: var(--numen-line-height-relaxed);
  overflow-wrap: anywhere;
}

.error-screen__action {
  margin-block-start: 1.5rem;
}

.error-screen__action:disabled {
  opacity: 0.5;
  cursor: default;
}
</style>
