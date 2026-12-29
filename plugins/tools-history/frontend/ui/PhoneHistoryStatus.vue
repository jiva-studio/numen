<script setup lang="ts">
/** What the history of the phone says under its rows: that it loads, that it failed, or that it is empty. */
import { Info } from '@lucide/vue'
import { Spinner } from '@numen/ui'
import type { TimelineStatus } from '../model/timeline'
import { t } from '../lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ status: TimelineStatus; failure: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ retry: [] }>()

/* -------------------------------- Handlers -------------------------------- */
function onRetry(): void {
  emit('retry')
}
</script>

<template>
  <Spinner v-if="status === 'loading'" class="history-phone-spinner" />
  <div v-else-if="status === 'failed'" class="history-phone-notice" role="alert">
    <Info class="history-phone-notice__icon" :size="20" aria-hidden="true" />
    <div class="history-phone-notice__body">
      <p class="history-phone-notice__title">{{ t('phone.notRead') }}</p>
      <p class="history-phone-notice__text">{{ failure }}</p>
      <button type="button" class="history-phone-notice__retry" @click="onRetry">
        {{ t('phone.retry') }}
      </button>
    </div>
  </div>
  <p v-else-if="status === 'empty'" class="history-phone-empty">{{ t('phone.empty') }}</p>
  <p v-else-if="status === 'unavailable'" class="history-phone-empty">
    {{ t('history.unavailable') }}
  </p>
</template>

<style scoped>
.history-phone-spinner {
  align-self: center;
}

.history-phone-empty {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  margin: 0;
  padding: 2rem 1.5rem;
  color: var(--numen-hushed);
  text-align: center;
}

.history-phone-notice {
  display: flex;
  gap: var(--numen-sheet-row-pad);
  align-items: flex-start;
  box-sizing: border-box;
  margin-block-end: 1.5rem;
  margin-inline: var(--numen-sheet-row-pad);
  padding: 1rem calc(var(--numen-sheet-inset) + var(--numen-sheet-row-pad));
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-raised);
}

.history-phone-notice__icon {
  flex: none;
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
}

.history-phone-notice__body {
  flex: 1;
  min-inline-size: 0;
}

.history-phone-notice__title,
.history-phone-notice__text {
  margin: 0;
  overflow-wrap: anywhere;
  text-wrap: pretty;
}

.history-phone-notice__title {
  line-height: var(--numen-phone-line);
}

.history-phone-notice__text {
  margin-block-start: 0.125rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height-relaxed);
}

.history-phone-notice__retry {
  min-block-size: 2.75rem;
  margin-block-end: -0.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--numen-radius-field);
  background: none;
  color: var(--numen-accent);
  font: inherit;
  font-weight: var(--numen-weight-medium);
  cursor: pointer;
}

.history-phone-notice__retry:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
}
</style>
