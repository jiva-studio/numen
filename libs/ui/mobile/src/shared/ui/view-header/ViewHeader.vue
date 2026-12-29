<script setup lang="ts">
/** The head of a view: its title, the buttons of the default slot, and a round button named `newLabel` that makes one more. */
import { Plus } from '@lucide/vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string; newLabel: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ new: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onNew(): void {
  emit('new')
}
</script>

<template>
  <header class="numen view-header">
    <h1 class="view-header__title">{{ title }}</h1>
    <slot />
    <button type="button" class="view-header__new" :aria-label="newLabel" @click="onNew">
      <Plus :size="20" aria-hidden="true" />
    </button>
  </header>
</template>

<style scoped>
.view-header {
  display: flex;
  flex: none;
  align-items: center;
  gap: 0.5rem;
}

.view-header__title {
  flex: 1;
  margin: 0;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}

.view-header__new {
  display: grid;
  place-items: center;
  inline-size: 2.25rem;
  block-size: 2.25rem;
  border: 0;
  border-radius: var(--numen-radius-sheet-row);
  background: var(--numen-accent);
  color: var(--numen-accent-ink);
  font: inherit;
  cursor: pointer;
}
</style>
