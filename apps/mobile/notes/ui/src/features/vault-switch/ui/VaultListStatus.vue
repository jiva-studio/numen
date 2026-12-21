<script setup lang="ts">
import { SheetStatus } from '@numen/mobile-ui'
import { WORDS } from '../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  isLoading: boolean
  problem: string
  detail: string
  isEmpty: boolean
}>()
</script>

<template>
  <div
    v-if="isLoading"
    class="vault-list-status"
    role="status"
    aria-busy="true"
    :aria-label="WORDS.loading"
  >
    <div v-for="row in 2" :key="row" class="vault-list-status__row" aria-hidden="true">
      <span class="vault-list-status__avatar" />
      <span class="vault-list-status__name" />
    </div>
  </div>
  <SheetStatus v-else-if="problem" :title="problem" :detail="detail" />
  <p v-else-if="isEmpty" class="vault-list-status" role="status">{{ WORDS.empty }}</p>
</template>

<style scoped>
.vault-list-status {
  margin: 0.5rem 0.75rem;
  color: var(--numen-hushed);
}

.vault-list-status__row {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  min-block-size: var(--numen-sheet-row);
  animation: vault-list-pulse 1.4s ease-in-out infinite alternate;
}

.vault-list-status__avatar,
.vault-list-status__name {
  background: var(--numen-rule);
}

.vault-list-status__avatar {
  inline-size: var(--numen-sheet-lead);
  block-size: var(--numen-sheet-lead);
  border-radius: 50%;
}

.vault-list-status__name {
  inline-size: 7rem;
  block-size: 0.75rem;
  border-radius: var(--numen-radius-sheet-row);
}

@keyframes vault-list-pulse {
  from {
    opacity: 0.55;
  }
  to {
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .vault-list-status__row {
    animation: none;
  }
}
</style>
