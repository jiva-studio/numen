<script setup lang="ts">
/** The button beside the recent notes of the phone that opens the history. */
import { t } from '../lib/t'

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onOpen(): void {
  emit('open')
}
</script>

<template>
  <button type="button" class="history-more" @click="onOpen">{{ t('recent.more') }}</button>
</template>

<style scoped>
.history-more {
  margin-block: -0.75rem;
  padding: 0.75rem;
  border: 0;
  border-radius: var(--numen-radius-field);
  background: none;
  color: var(--numen-accent);
  font: inherit;
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-medium);
  cursor: pointer;
}

.history-more:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
}
</style>
