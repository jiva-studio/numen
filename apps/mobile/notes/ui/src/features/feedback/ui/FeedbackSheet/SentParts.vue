<script setup lang="ts">
/** What will be sent, each part under its name. A long reply scrolls in its place. */
import { t } from '@/shared/lib/t'
import type { SentPart } from '../../lib/sentParts'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ parts: readonly SentPart[] }>()
</script>

<template>
  <section class="sent-parts" :aria-label="t('feedback.whatIsSent')">
    <h3 class="sent-parts__heading">{{ t('feedback.whatIsSent') }}</h3>
    <dl class="sent-parts__parts" tabindex="0">
      <template v-for="part in parts" :key="part.name">
        <dt class="sent-parts__name">{{ part.name }}</dt>
        <dd class="sent-parts__value">{{ part.text }}</dd>
      </template>
    </dl>
  </section>
</template>

<style scoped>
.sent-parts {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  flex: none;
  padding: 0 var(--numen-sheet-row-pad) 0.5rem;
  font-size: var(--numen-text-2);
}

.sent-parts__heading {
  margin: 0;
  font-size: inherit;
  font-weight: var(--numen-weight-semibold);
}

.sent-parts__parts {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 0.25rem 0.75rem;
  max-block-size: 12rem;
  margin: 0;
  overflow-y: auto;
}

.sent-parts__parts:focus-visible {
  outline: var(--numen-ring-width) solid var(--numen-ring);
}

.sent-parts__name {
  color: var(--numen-hushed);
}

.sent-parts__value {
  min-inline-size: 0;
  margin: 0;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
</style>
