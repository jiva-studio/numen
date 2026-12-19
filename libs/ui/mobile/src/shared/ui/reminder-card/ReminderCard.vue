<script setup lang="ts">
/**
 * A reminder the person can close: a card with a title, a text and one action. The card is a region named by its
 * title; whoever draws it decides when it is shown again after a close.
 */
import { X } from '@lucide/vue'
import { Button } from '@numen/ui'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string; text: string; actionLabel: string; closeLabel: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: []; close: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onAct(): void {
  emit('act')
}

function onClose(): void {
  emit('close')
}
</script>

<template>
  <section class="numen reminder-card card-numen rise-numen" :aria-label="title">
    <div class="reminder-card__body">
      <p class="reminder-card__title">{{ title }}</p>
      <p v-if="text" class="reminder-card__text">{{ text }}</p>
      <Button class="reminder-card__action" variant="outline" @click="onAct">
        {{ actionLabel }}
      </Button>
    </div>
    <button type="button" class="reminder-card__close" :aria-label="closeLabel" @click="onClose">
      <X :size="20" aria-hidden="true" />
    </button>
  </section>
</template>

<style scoped>
.reminder-card {
  display: flex;
  align-items: flex-start;
  box-sizing: border-box;
  min-inline-size: 0;
  background: var(--numen-caution-bg);
  color: var(--numen-caution-fg);
  font-size: var(--numen-phone-text);
}

.reminder-card__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0.5rem;
  min-inline-size: 0;
  padding: 0.875rem 0 0.875rem 1.125rem;
}

.reminder-card__title {
  margin: 0;
  font-weight: var(--numen-weight-semibold);
  overflow-wrap: anywhere;
}

.reminder-card__text {
  margin: 0;
  line-height: var(--numen-line-height-relaxed);
  overflow-wrap: anywhere;
}

.reminder-card__action {
  align-self: flex-start;
  min-block-size: 2.75rem;
}

.reminder-card__close {
  display: grid;
  flex: none;
  place-items: center;
  inline-size: 2.75rem;
  block-size: 2.75rem;
  margin: 0.125rem 0.25rem 0 0;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  cursor: pointer;
}

.reminder-card__close:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
  outline-offset: calc(-1 * var(--numen-ring-width));
  border-radius: var(--numen-radius-sheet);
}
</style>
