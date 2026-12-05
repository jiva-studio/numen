<script setup lang="ts">
/** The head band of a dialog: the title, the hint under it and the button that closes the dialog. */
import { X } from '@lucide/vue'

defineProps<{ label: string; hint: string; titleId: string; hintId: string }>()

const emit = defineEmits<{ (event: 'close'): void }>()
</script>

<template>
  <header class="dialog__head">
    <h2 :id="titleId" class="dialog__title">{{ label }}</h2>
    <p v-if="hint !== ''" :id="hintId" class="dialog__hint">{{ hint }}</p>
    <button type="button" class="dialog__close" aria-label="Close" @click="emit('close')">
      <X :size="16" aria-hidden="true" />
    </button>
  </header>
</template>

<style scoped>
.dialog__head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 0.25rem var(--numen-inset);
  flex: none;
  min-block-size: 3rem;
  box-sizing: border-box;
  padding: var(--numen-inset) var(--numen-inset) var(--numen-inset)
    var(--numen-gutter);
  border-block-end: var(--numen-stroke) solid var(--numen-field-border);
  background: color-mix(in oklab, var(--numen-raised), var(--numen-ink) 4%);
}

.dialog[data-size='lg'] .dialog__title,
.dialog[data-size='xl'] .dialog__title {
  font-size: var(--numen-title-size);
}

.dialog__title {
  margin: 0;
  font-size: var(--numen-font-size);
  font-weight: 600;
}

.dialog__close {
  display: grid;
  grid-row: 1;
  grid-column: 2;
  place-items: center;
  inline-size: 1.5rem;
  block-size: 1.5rem;
  padding: 0;
  border: 0;
  border-radius: var(--numen-radius-tight);
  background: none;
  color: var(--numen-hushed);
  cursor: pointer;
}

.dialog__close:hover {
  color: var(--numen-ink);
}

.dialog__close:focus-visible {
  outline: var(--numen-stroke) solid var(--numen-accent);
}

.dialog__hint {
  grid-column: 1;
  margin: 0;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
